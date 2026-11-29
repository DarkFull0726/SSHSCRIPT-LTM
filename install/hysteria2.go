package install

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

const (
	hysteria2Version  = "app/v2.14.0"
	hysteria2URL      = "https://github.com/HyNetworks/hysteria/releases/download/" + hysteria2Version + "/hysteria-linux-amd64"
	hysteria2SHA256    = "fc25edff9948708cb00a4ff01f3bccde677660aca050133bb1ad46c6860362d2" // calculado a mano el 2026-11-29; ver nota en download.go
	hysteria2Dir       = "/etc/ltmproto/hysteria2"
	hysteria2Bin       = "/usr/local/bin/ltm-hysteria2"
	hysteria2Port      = 38710 // distinto de 36711/36712 (Hysteria v1 / UDP Custom del script original) y de 5667 (ZIV)
)

func init() {
	Register(Protocol{Name: "hysteria2", Install: installHysteria2})
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func installHysteria2(opts Options) (Summary, error) {
	var sum Summary
	if err := os.MkdirAll(hysteria2Dir, 0o700); err != nil {
		return sum, err
	}

	if _, err := os.Stat(hysteria2Bin); err != nil {
		if err := DownloadVerified(hysteria2URL, hysteria2Bin, hysteria2SHA256, 0o755); err != nil {
			return sum, fmt.Errorf("hysteria2: %w", err)
		}
	}

	certPath := filepath.Join(hysteria2Dir, "server.crt")
	keyPath := filepath.Join(hysteria2Dir, "server.key")
	if _, err := os.Stat(certPath); err != nil {
		cn := opts.Domain
		if cn == "" {
			cn = opts.ServerIP
		}
		if err := genSelfSignedCert(certPath, keyPath, cn); err != nil {
			return sum, fmt.Errorf("hysteria2 cert: %w", err)
		}
	}

	pass := randomHex(8)
	passFile := filepath.Join(hysteria2Dir, "password")
	if existing, err := os.ReadFile(passFile); err == nil && len(existing) > 0 {
		pass = string(existing)
	} else {
		_ = os.WriteFile(passFile, []byte(pass), 0o600)
	}

	cfg := fmt.Sprintf(`listen: :%d
tls:
  cert: %s
  key: %s
auth:
  type: password
  password: "%s"
masquerade:
  type: proxy
  proxy:
    url: https://news.ycombinator.com/
    rewriteHost: true
`, hysteria2Port, certPath, keyPath, pass)
	cfgPath := filepath.Join(hysteria2Dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		return sum, err
	}

	unit := fmt.Sprintf(`[Unit]
Description=Hysteria2 (LTM)
After=network.target

[Service]
Type=simple
ExecStart=%s server --config %s
Restart=always
RestartSec=3
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=%s
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
`, hysteria2Bin, cfgPath, hysteria2Dir)
	if err := WriteSystemdUnit("ltm-hysteria2", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-hysteria2"); err != nil {
		return sum, err
	}

	host := opts.Domain
	if host == "" {
		host = opts.ServerIP
	}
	sum.Add("Hysteria2  puerto UDP %d  host %s  password %s  (TLS autofirmado: en el cliente marca \"insecure\"/\"ignorar certificado\" si no usaste dominio)", hysteria2Port, host, pass)
	return sum, nil
}
