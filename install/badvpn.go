package install

import "fmt"

const (
	badvpnBin  = "/usr/local/bin/ltm-badvpn-udpgw"
	badvpnPort = 7200
)

func init() {
	Register(Protocol{Name: "badvpn", Install: installBadVPN})
}

func installBadVPN(opts Options) (Summary, error) {
	var sum Summary
	if err := EnsureAsset("badvpn-udpgw", badvpnBin, 0o755); err != nil {
		return sum, fmt.Errorf("badvpn: %w", err)
	}
	unit := fmt.Sprintf(`[Unit]
Description=BadVPN UDP Gateway (LTM)
After=network.target

[Service]
Type=simple
ExecStart=%s --listen-addr 127.0.0.1:%d --max-clients 500 --max-connections-for-client 10
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, badvpnBin, badvpnPort)
	if err := WriteSystemdUnit("ltm-badvpn", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-badvpn"); err != nil {
		return sum, err
	}
	sum.Add("BadVPN UDP Gateway  127.0.0.1:%d (lo usa el cliente SSH para tunelizar UDP, p. ej. juegos)", badvpnPort)
	return sum, nil
}
