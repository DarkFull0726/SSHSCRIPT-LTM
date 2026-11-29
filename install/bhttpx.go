package install

import (
	"fmt"
	"os"
)

const (
	bhttpxBin  = "/usr/local/bin/ltm-bhttpx"
	bhttpxDir  = "/etc/ltmproto/bhttpx"
	bhttpxPort = 8890
)

func init() {
	Register(Protocol{Name: "bhttpx", Install: installBHTTPX})
}

func installBHTTPX(opts Options) (Summary, error) {
	var sum Summary
	if err := os.MkdirAll(bhttpxDir, 0o700); err != nil {
		return sum, err
	}
	if err := EnsureAsset("bhttpx-server", bhttpxBin, 0o755); err != nil {
		return sum, fmt.Errorf("bhttpx: %w", err)
	}

	tokenFile := bhttpxDir + "/token"
	token := randomHex(12)
	if existing, err := os.ReadFile(tokenFile); err == nil && len(existing) > 0 {
		token = string(existing)
	} else {
		_ = os.WriteFile(tokenFile, []byte(token), 0o600)
	}

	unit := fmt.Sprintf(`[Unit]
Description=BHTTPX (bonded lanes, LTM) -> SSH local
After=network.target

[Service]
Type=simple
ExecStart=%s -listen 127.0.0.1:%d -target 127.0.0.1:22 -token %s -shared-tls
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, bhttpxBin, bhttpxPort, token)
	if err := WriteSystemdUnit("ltm-bhttpx", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-bhttpx"); err != nil {
		return sum, err
	}

	sum.Add("BHTTPX  127.0.0.1:%d (entra por el proxy WS puerto 80, X-Real-Host: 127.0.0.1:%d)  token %s", bhttpxPort, bhttpxPort, token)
	return sum, nil
}
