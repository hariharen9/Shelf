package server

import (
	"bufio"
	"crypto/tls"
	"io"
	"net"
	"net/url"
	"strings"
	"time"
)

// smartTLSListener multiplexes HTTPS (TLS ClientHello 0x16) and plain HTTP on a single TCP port.
// Loopback HTTP requests pass through directly for local desktop/CLI clients, while non-loopback
// HTTP requests receive an immediate 302 redirect to the HTTPS URL.
type smartTLSListener struct {
	net.Listener
	tlsCfg   *tls.Config
	httpsURL string
}

func newSmartTLSListener(ln net.Listener, tlsCfg *tls.Config, httpsURL string) net.Listener {
	return &smartTLSListener{
		Listener: ln,
		tlsCfg:   tlsCfg,
		httpsURL: strings.TrimRight(httpsURL, "/"),
	}
}

func (l *smartTLSListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		var first [1]byte
		n, err := io.ReadFull(c, first[:])
		_ = c.SetReadDeadline(time.Time{})
		if err != nil || n == 0 {
			_ = c.Close()
			continue
		}
		pc := &peekConn{Conn: c, first: first[0], unread: true}
		if first[0] == 0x16 {
			return tls.Server(pc, l.tlsCfg), nil
		}
		if isLoopbackConn(c.RemoteAddr()) {
			return pc, nil
		}
		go redirectToHTTPS(pc, l.httpsURL)
	}
}

func isLoopbackConn(addr net.Addr) bool {
	ta, ok := addr.(*net.TCPAddr)
	if !ok {
		return false
	}
	return ta.IP.IsLoopback()
}

func redirectToHTTPS(c net.Conn, fallbackBase string) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(c)
	reqLine, err := br.ReadString('\n')
	if err != nil {
		return
	}
	path := "/"
	if parts := strings.Fields(reqLine); len(parts) >= 2 && strings.HasPrefix(parts[1], "/") {
		path = parts[1]
	}
	host := ""
	for {
		line, err := br.ReadString('\n')
		if err != nil || strings.TrimSpace(line) == "" {
			break
		}
		if len(line) > 5 && strings.EqualFold(line[:5], "host:") {
			host = strings.TrimSpace(line[5:])
		}
	}
	target := fallbackBase + path
	if host != "" {
		target = "https://" + host + path
	} else if u, err := url.Parse(fallbackBase); err == nil && u.Host != "" {
		target = "https://" + u.Host + path
	}
	_, _ = io.WriteString(c, "HTTP/1.1 302 Found\r\nLocation: "+target+"\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
}

type peekConn struct {
	net.Conn
	first  byte
	unread bool
}

func (p *peekConn) Read(b []byte) (int, error) {
	if p.unread && len(b) > 0 {
		b[0] = p.first
		p.unread = false
		if len(b) == 1 {
			return 1, nil
		}
		n, err := p.Conn.Read(b[1:])
		return n + 1, err
	}
	return p.Conn.Read(b)
}
