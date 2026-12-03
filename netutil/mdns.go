package netutil

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
)

const (
	mdnsPort  = 5353
	dnsTypeA  = 1
	dnsTypePT = 12
	dnsTypeTX = 16
	dnsTypeSR = 33
	dnsTypeAN = 255
)

// MDNSConfig configures the local mDNS responder for <Host>.local and _http._tcp.local.
type MDNSConfig struct {
	Host string // e.g. "shelf" -> shelf.local
	IP   net.IP // IPv4 address to advertise
	Port int
}

// StartMDNS starts a lightweight RFC 6762 mDNS responder until ctx is canceled.
// If binding UDP 5353 fails (e.g. firewall/permission), it returns the error without blocking.
func StartMDNS(ctx context.Context, cfg MDNSConfig) error {
	if cfg.Host == "" {
		cfg.Host = "shelf"
	}
	ip4 := cfg.IP.To4()
	if ip4 == nil {
		ip4 = net.ParseIP(PrimaryIP()).To4()
	}
	if ip4 == nil {
		return nil
	}

	maddr := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: mdnsPort}
	lc := net.ListenConfig{Control: setSocketReuseAddr}
	pc, err := lc.ListenPacket(ctx, "udp4", ":5353")
	if err != nil {
		return err
	}
	conn, ok := pc.(*net.UDPConn)
	if !ok {
		_ = pc.Close()
		return nil
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		_ = conn.Close()
		return err
	}
	var grp, ifIP [4]byte
	copy(grp[:], maddr.IP.To4())
	copy(ifIP[:], ip4)
	if err := joinIPv4Multicast(raw, grp, ifIP); err != nil {
		_ = conn.Close()
		return err
	}

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	go func() {
		buf := make([]byte, 1500)
		for {
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if resp := buildMDNSResponse(buf[:n], cfg.Host, ip4, cfg.Port); len(resp) > 0 {
				_, _ = conn.WriteToUDP(resp, maddr)
				_, _ = conn.WriteToUDP(resp, src)
			}
		}
	}()
	return nil
}

func buildMDNSResponse(pkt []byte, host string, ip4 net.IP, port int) []byte {
	if len(pkt) < 12 {
		return nil
	}
	flags := binary.BigEndian.Uint16(pkt[2:4])
	if flags&0x8000 != 0 {
		return nil // ignore responses
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	if qdCount == 0 {
		return nil
	}

	hostFQDN := strings.ToLower(strings.TrimSuffix(host, ".local")) + ".local."
	svcType := "_http._tcp.local."
	svcInst := "Shelf." + svcType

	off := 12
	var answers [][]byte
	for i := 0; i < qdCount && off < len(pkt); i++ {
		qname, nextOff, ok := readDNSName(pkt, off)
		if !ok || nextOff+4 > len(pkt) {
			break
		}
		qtype := binary.BigEndian.Uint16(pkt[nextOff : nextOff+2])
		off = nextOff + 4
		qn := strings.ToLower(qname)

		if qn == hostFQDN && (qtype == dnsTypeA || qtype == dnsTypeAN) {
			answers = append(answers, rrA(hostFQDN, ip4))
		} else if qn == svcType && (qtype == dnsTypePT || qtype == dnsTypeAN) {
			answers = append(answers, rrPTR(svcType, svcInst))
			answers = append(answers, rrSRV(svcInst, hostFQDN, port))
			answers = append(answers, rrTXT(svcInst, "path=/"))
			answers = append(answers, rrA(hostFQDN, ip4))
		} else if qn == strings.ToLower(svcInst) && (qtype == dnsTypeSR || qtype == dnsTypeTX || qtype == dnsTypeAN) {
			answers = append(answers, rrSRV(svcInst, hostFQDN, port))
			answers = append(answers, rrTXT(svcInst, "path=/"))
			answers = append(answers, rrA(hostFQDN, ip4))
		}
	}
	if len(answers) == 0 {
		return nil
	}

	out := make([]byte, 12)
	binary.BigEndian.PutUint16(out[2:4], 0x8400) // QR=1, AA=1
	binary.BigEndian.PutUint16(out[6:8], uint16(len(answers)))
	for _, a := range answers {
		out = append(out, a...)
	}
	return out
}

func readDNSName(pkt []byte, off int) (string, int, bool) {
	var labels []string
	jumped := false
	retOff := off
	for steps := 0; steps < 64 && off < len(pkt); steps++ {
		l := int(pkt[off])
		if l == 0 {
			if !jumped {
				retOff = off + 1
			}
			return strings.Join(labels, ".") + ".", retOff, true
		}
		if l&0xC0 == 0xC0 {
			if off+1 >= len(pkt) {
				return "", 0, false
			}
			if !jumped {
				retOff = off + 2
				jumped = true
			}
			off = int(binary.BigEndian.Uint16(pkt[off:off+2]) & 0x3FFF)
			continue
		}
		off++
		if off+l > len(pkt) {
			return "", 0, false
		}
		labels = append(labels, string(pkt[off:off+l]))
		off += l
	}
	return "", 0, false
}

func encodeDNSName(name string) []byte {
	name = strings.TrimSuffix(name, ".")
	var out []byte
	for _, seg := range strings.Split(name, ".") {
		if seg == "" {
			continue
		}
		out = append(out, byte(len(seg)))
		out = append(out, seg...)
	}
	return append(out, 0)
}

func appendRR(name string, rtype uint16, rdata []byte) []byte {
	out := encodeDNSName(name)
	var hdr [10]byte
	binary.BigEndian.PutUint16(hdr[0:2], rtype)
	binary.BigEndian.PutUint16(hdr[2:4], 1)   // IN
	binary.BigEndian.PutUint32(hdr[4:8], 120) // TTL 120s
	binary.BigEndian.PutUint16(hdr[8:10], uint16(len(rdata)))
	out = append(out, hdr[:]...)
	return append(out, rdata...)
}

func rrA(name string, ip4 net.IP) []byte {
	return appendRR(name, dnsTypeA, ip4.To4())
}

func rrPTR(name, target string) []byte {
	return appendRR(name, dnsTypePT, encodeDNSName(target))
}

func rrSRV(name, target string, port int) []byte {
	var hdr [6]byte
	binary.BigEndian.PutUint16(hdr[4:6], uint16(port))
	rdata := append(hdr[:], encodeDNSName(target)...)
	return appendRR(name, dnsTypeSR, rdata)
}

func rrTXT(name, kv string) []byte {
	rdata := append([]byte{byte(len(kv))}, kv...)
	return appendRR(name, dnsTypeTX, rdata)
}
