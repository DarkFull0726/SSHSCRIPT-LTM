package install

import (
	"fmt"
	"os"
)

const (
	tuicVersion = "tuic-server-1.0.0"
	tuicURL     = "https://github.com/tuic-protocol/tuic/releases/download/" + tuicVersion + "/tuic-server-1.0.0-x86_64-unknown-linux-musl"
	tuicSHA256  = "adb808944ca829857bf408d2ee438a156e8171543dbbed3e94964b66b4135393" // publicado por el propio proyecto (.sha256sum), verificado el 2026-11-29
	tuicBin     = "/usr/local/bin/ltm-tuic"
	tuicDir     = "/etc/ltmproto/tuic"
	tuicPort    = 38711
)

func init() {
	Register(Protocol{Name: "tuic", Install: installTUIC})
}

func installTUIC(opts Options) (Summary, error) {
	var sum Summary
	if err := os.MkdirAll(tuicDir, 0o700); err != nil {
		return sum, err
	}
	if _, err := os.Stat(tuicBin); err != nil {
		if err := DownloadVerified(tuicURL, tuicBin, tuicSHA256, 0o755); err != nil {
			return sum, fmt.Errorf("tuic: %w", err)
		}
	}

	certPath, keyPath := tuicDir+"/server.crt", tuicDir+"/server.key"
	if _, err := os.Stat(certPath); err != nil {
		cn := opts.Domain
		if cn == "" {
			cn = opts.ServerIP
		}
		if err := genSelfSignedCert(certPath, keyPath, cn); err != nil {
			return sum, fmt.Errorf("tuic cert: %w", err)
		}
	}

	// Idempotente: si ya hay config se conserva (regenerarla cambiaría usuario y contraseña de todos).
	if _, err := os.Stat(tuicDir + "/config.json"); err == nil {
		if err := EnableStart("ltm-tuic"); err != nil {
			return sum, err
		}
		sum.Add("TUIC ya estaba instalado (puerto UDP %d): se conserva la configuración.", tuicPort)
		return sum, nil
	}

	uid := uuidv4()
	pass := randomHex(8)
	cfg := fmt.Sprintf(`{
  "server": "[::]:%d",
  "users": {
    "%s": "%s"
  },
  "certificate": "%s",
  "private_key": "%s",
  "congestion_control": "bbr",
  "alpn": ["h3"],
  "udp_relay_ipv6": false,
  "zero_rtt_handshake": false,
  "dual_stack": true,
  "auth_timeout": "3s",
  "max_idle_time": "10s",
  "max_external_packet_size": 1500,
  "send_window": 16777216,
  "receive_window": 16777216,
  "gc_interval": "3s",
  "gc_lifetime": "15s",
  "log_level": "warn"
}
`, tuicPort, uid, pass, certPath, keyPath)
	cfgPath := tuicDir + "/config.json"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		return sum, err
	}

	unit := fmt.Sprintf(`[Unit]
Description=TUIC (LTM)
After=network.target

[Service]
Type=simple
ExecStart=%s -c %s
Restart=always
RestartSec=3
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
`, tuicBin, cfgPath)
	if err := WriteSystemdUnit("ltm-tuic", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-tuic"); err != nil {
		return sum, err
	}

	host := opts.Domain
	if host == "" {
		host = opts.ServerIP
	}
	sum.Add("TUIC  puerto UDP %d  host %s  uuid %s  password %s  (TLS autofirmado: \"skip-cert-verify\" en el cliente si no usaste dominio)", tuicPort, host, uid, pass)
	return sum, nil
}
