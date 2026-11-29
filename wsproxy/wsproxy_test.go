package wsproxy

import (
	"bufio"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestResolveTargetRejectsBypass(t *testing.T) {
	bad := []string{
		"127.0.0.1.atacante.com:80", // el bug original: empezaba por "127.0.0.1"
		"localhost:22",              // nombres no se aceptan, solo IP literal
		"127.0.0.1@evil.com:22",
		"example.com:443",
		"127.0.0.1:99999",
		"127.0.0.1:0",
		"127.0.0.1:abc",
		"[::ffff:7f00:1.evil.com]:22",
	}
	for _, h := range bad {
		if _, _, ok := resolveTarget(h, "127.0.0.1", 22); ok {
			t.Errorf("debió rechazar %q", h)
		}
	}
	if ip, port, ok := resolveTarget("127.0.0.1:8883", "127.0.0.1", 22); !ok || ip != "127.0.0.1" || port != 8883 {
		t.Errorf("legítimo mal resuelto: %v %v %v", ip, port, ok)
	}
	if ip, port, ok := resolveTarget("", "127.0.0.1", 22); !ok || ip != "127.0.0.1" || port != 22 {
		t.Errorf("default mal resuelto: %v %v %v", ip, port, ok)
	}
}

// Integración: un "SSH" falso en loopback; el proxy debe llegar a él solo si está en la lista blanca.
func TestProxyEndToEnd(t *testing.T) {
	backend, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	go func() {
		for {
			c, err := backend.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); c.Write([]byte("SSH-2.0-fake\r\n")) }()
		}
	}()
	bport := backend.Addr().(*net.TCPAddr).Port

	front, _ := net.Listen("tcp", "127.0.0.1:0")
	faddr := front.Addr().String()
	front.Close()
	go Run(Config{ListenAddr: faddr, DefaultHost: "127.0.0.1", DefaultPort: bport,
		Allowed: []Target{{Host: "127.0.0.1", Port: bport}}, StatusLine: "200 OK"})
	time.Sleep(200 * time.Millisecond)

	ask := func(hdr string) string {
		c, err := net.DialTimeout("tcp", faddr, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		io.WriteString(c, "CONNECT / HTTP/1.1\r\n"+hdr+"\r\n")
		b, _ := io.ReadAll(bufio.NewReader(c))
		return string(b)
	}

	if out := ask(""); !strings.Contains(out, "SSH-2.0-fake") {
		t.Errorf("el tráfico legítimo no llegó al destino: %q", out)
	}
	if out := ask("X-Real-Host: 127.0.0.1.evil.com:" + strconv.Itoa(bport) + "\r\n"); strings.Contains(out, "SSH-2.0") || !strings.Contains(out, "400") {
		t.Errorf("el bypass de prefijo NO se rechazó: %q", out)
	}
	if out := ask("X-Real-Host: 127.0.0.1:" + strconv.Itoa(bport+1) + "\r\n"); strings.Contains(out, "SSH-2.0") || !strings.Contains(out, "403") {
		t.Errorf("un puerto no declarado NO se rechazó: %q", out)
	}
}
