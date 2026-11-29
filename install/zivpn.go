package install

import (
	"encoding/json"
	"fmt"
	"os"
)

const (
	zivpnBin  = "/usr/local/bin/ltm-zivpn"
	zivpnDir  = "/etc/ltmproto/zivpn"
	zivpnPort = 5667
)

func init() {
	Register(Protocol{Name: "zivpn", Install: installZivpn})
}

type zivpnConfig struct {
	Listen string         `json:"listen"`
	Cert   string         `json:"cert"`
	Key    string         `json:"key"`
	Obfs   string         `json:"obfs"`
	Auth   map[string]any `json:"auth"`
}

func installZivpn(opts Options) (Summary, error) {
	var sum Summary
	if err := os.MkdirAll(zivpnDir, 0o700); err != nil {
		return sum, err
	}
	if err := EnsureAsset("zivpn", zivpnBin, 0o755); err != nil {
		return sum, fmt.Errorf("zivpn: %w", err)
	}

	certPath, keyPath := zivpnDir+"/zivpn.crt", zivpnDir+"/zivpn.key"
	if _, err := os.Stat(certPath); err != nil {
		cn := opts.Domain
		if cn == "" {
			cn = opts.ServerIP
		}
		if err := genSelfSignedCert(certPath, keyPath, cn); err != nil {
			return sum, fmt.Errorf("zivpn cert: %w", err)
		}
	}

	pass := randomHex(8)
	passFile := zivpnDir + "/password"
	if existing, err := os.ReadFile(passFile); err == nil && len(existing) > 0 {
		pass = string(existing)
	} else {
		_ = os.WriteFile(passFile, []byte(pass), 0o600)
	}

	cfg := zivpnConfig{
		Listen: fmt.Sprintf(":%d", zivpnPort), Cert: certPath, Key: keyPath, Obfs: "zivpn",
		Auth: map[string]any{"mode": "passwords", "config": []string{pass}},
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	cfgPath := zivpnDir + "/config.json"
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		return sum, err
	}

	unit := fmt.Sprintf(`[Unit]
Description=ZIVPN UDP (LTM)
After=network.target

[Service]
Type=simple
ExecStart=%s server -c %s
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, zivpnBin, cfgPath)
	if err := WriteSystemdUnit("ltm-zivpn", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-zivpn"); err != nil {
		return sum, err
	}

	sum.Add("ZIVPN  puerto UDP %d  password %s", zivpnPort, pass)
	return sum, nil
}
