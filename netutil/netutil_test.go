package netutil

import "testing"

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"hello.txt", "hello.txt"},
		{`C:\Users\me\photo.jpg`, "photo.jpg"},
		{"../../etc/passwd", "passwd"},
		{"bad:name*?.txt", "bad_name__.txt"},
		{"   ", "file"},
		{"..", "file"},
	}
	for _, tc := range cases {
		if got := SanitizeFilename(tc.in); got != tc.want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHumanSize(t *testing.T) {
	if got := HumanSize(512); got != "512 B" {
		t.Fatalf("got %q, want 512 B", got)
	}
	if got := HumanSize(1536); got != "1.5 KB" {
		t.Fatalf("got %q, want 1.5 KB", got)
	}
}

func TestImageMIME(t *testing.T) {
	if ct, ok := ImageMIME("pic.PNG"); !ok || ct != "image/png" {
		t.Fatalf("got (%q, %v), want (image/png, true)", ct, ok)
	}
	if _, ok := ImageMIME("doc.pdf"); ok {
		t.Fatalf("expected false for pdf")
	}
}

func TestInlineMIME(t *testing.T) {
	cases := []struct {
		file, wantCat string
		wantOK        bool
	}{
		{"clip.mp4", "video", true},
		{"song.mp3", "audio", true},
		{"doc.pdf", "pdf", true},
		{"main.go", "text", true},
		{"archive.zip", "", false},
	}
	for _, tc := range cases {
		_, cat, ok := InlineMIME(tc.file)
		if ok != tc.wantOK || cat != tc.wantCat {
			t.Errorf("InlineMIME(%q) = (%q, %v), want (%q, %v)", tc.file, cat, ok, tc.wantCat, tc.wantOK)
		}
	}
}
