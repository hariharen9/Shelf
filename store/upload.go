package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"shelf/netutil"
)

const DefaultChunkSize = 4 << 20 // 4 MiB

// StaleUploadAge is how long an abandoned chunked upload is kept before the
// sweeper reclaims its .part and .json files from <dir>/tmp.
const StaleUploadAge = 24 * time.Hour

var (
	ErrUploadNotFound = errors.New("upload session not found")
	ErrOffsetMismatch = errors.New("upload offset mismatch")
)

// UploadSession tracks an in-progress chunked upload in <dir>/tmp.
type UploadSession struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	TTL     int    `json:"ttl,omitempty"`
	MaxHits int    `json:"maxHits,omitempty"`
	From    string `json:"from,omitempty"`
}

func (s *Store) tmpDir() string {
	return filepath.Join(s.dir, "tmp")
}

// InitUpload creates or resumes a chunked upload session, returning the session and current byte offset.
func (s *Store) InitUpload(existingID, rawName string, size int64, from string, ttlSec, maxHits int) (UploadSession, int64, error) {
	if size < 0 {
		return UploadSession{}, 0, errors.New("invalid size")
	}
	lim := s.Limits()
	if lim.MaxFileSize > 0 && size > lim.MaxFileSize {
		return UploadSession{}, 0, ErrFileTooLarge
	}
	if lim.MaxStorage > 0 && size > lim.MaxStorage {
		return UploadSession{}, 0, ErrQuotaExceeded
	}
	if err := os.MkdirAll(s.tmpDir(), 0o755); err != nil {
		return UploadSession{}, 0, err
	}

	if existingID != "" {
		metaPath := filepath.Join(s.tmpDir(), netutil.SanitizeFilename(existingID)+".json")
		partPath := filepath.Join(s.tmpDir(), netutil.SanitizeFilename(existingID)+".part")
		if b, err := os.ReadFile(metaPath); err == nil {
			var sess UploadSession
			if json.Unmarshal(b, &sess) == nil && sess.Size == size {
				info, statErr := os.Stat(partPath)
				if statErr == nil {
					return sess, info.Size(), nil
				}
			}
		}
	}

	sess := UploadSession{
		ID:      netutil.RandomHex(8),
		Name:    netutil.SanitizeFilename(rawName),
		Size:    size,
		TTL:     ttlSec,
		MaxHits: maxHits,
		From:    from,
	}
	metaPath := filepath.Join(s.tmpDir(), sess.ID+".json")
	partPath := filepath.Join(s.tmpDir(), sess.ID+".part")
	b, _ := json.Marshal(sess)
	if err := os.WriteFile(metaPath, b, 0o600); err != nil {
		return UploadSession{}, 0, err
	}
	f, err := os.Create(partPath)
	if err != nil {
		_ = os.Remove(metaPath)
		return UploadSession{}, 0, err
	}
	_ = f.Close()
	return sess, 0, nil
}

// AppendChunk appends r to an in-progress upload at expectedOffset, returning the new offset.
func (s *Store) AppendChunk(id string, expectedOffset int64, r io.Reader) (int64, error) {
	id = netutil.SanitizeFilename(id)
	metaPath := filepath.Join(s.tmpDir(), id+".json")
	partPath := filepath.Join(s.tmpDir(), id+".part")

	b, err := os.ReadFile(metaPath)
	if err != nil {
		return 0, ErrUploadNotFound
	}
	var sess UploadSession
	if err := json.Unmarshal(b, &sess); err != nil {
		return 0, ErrUploadNotFound
	}

	info, err := os.Stat(partPath)
	if err != nil {
		return 0, ErrUploadNotFound
	}
	if info.Size() != expectedOffset {
		return info.Size(), ErrOffsetMismatch
	}

	f, err := os.OpenFile(partPath, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return info.Size(), err
	}
	remaining := sess.Size - expectedOffset
	if remaining < 0 {
		remaining = 0
	}
	n, err := io.Copy(f, io.LimitReader(r, remaining+1))
	_ = f.Close()
	if err != nil {
		return info.Size(), err
	}
	newOff := info.Size() + n
	if newOff > sess.Size {
		_ = os.Truncate(partPath, sess.Size)
		return sess.Size, ErrFileTooLarge
	}
	return newOff, nil
}

// FinishUpload finalizes a completed chunked upload and moves it into the shelf store.
func (s *Store) FinishUpload(id string) (Item, error) {
	id = netutil.SanitizeFilename(id)
	metaPath := filepath.Join(s.tmpDir(), id+".json")
	partPath := filepath.Join(s.tmpDir(), id+".part")

	b, err := os.ReadFile(metaPath)
	if err != nil {
		return Item{}, ErrUploadNotFound
	}
	var sess UploadSession
	if err := json.Unmarshal(b, &sess); err != nil {
		return Item{}, ErrUploadNotFound
	}
	info, err := os.Stat(partPath)
	if err != nil || info.Size() != sess.Size {
		return Item{}, ErrOffsetMismatch
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSpaceLocked(sess.Size); err != nil {
		return Item{}, err
	}

	blobID := netutil.RandomHex(6)
	dstPath := filepath.Join(s.filesDir, blobID)
	if err := os.Rename(partPath, dstPath); err != nil {
		return Item{}, err
	}
	_ = os.Remove(metaPath)

	var sum string
	if hf, err := os.Open(dstPath); err == nil {
		h := sha256.New()
		if _, err := io.Copy(h, hf); err == nil {
			sum = hex.EncodeToString(h.Sum(nil))
		}
		_ = hf.Close()
	}

	_, isImg := netutil.ImageMIME(sess.Name)
	now := time.Now()
	maxHits := sess.MaxHits
	if maxHits < 0 {
		maxHits = 0
	}
	it := Item{
		ID:      blobID,
		Kind:    KindFile,
		Name:    sess.Name,
		Size:    sess.Size,
		Time:    now.UnixMilli(),
		From:    sess.From,
		MaxHits: maxHits,
		Img:     isImg,
		SHA256:  sum,
	}
	if d := ParseTTL(sess.TTL); d > 0 {
		it.Expires = now.Add(d).UnixMilli()
	}

	s.items = append(s.items, it)
	s.save()
	return it, nil
}
