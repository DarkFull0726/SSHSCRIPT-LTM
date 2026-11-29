package install

import (
	"fmt"
	"os"
	"os/exec"
)

const shadowsocksPort = 8388

func init() {
	Register(Protocol{Name: "shadowsocks", Install: installShadowsocks})
}

func installShadowsocks(opts Options) (Summary, error) {
	var sum Summary
	if err := exec.Command("apt-get", "install", "-y", "-qq", "shadowsocks-libev").Run(); err != nil {
		return sum, fmt.Errorf("shadowsocks: instalando paquete: %w", err)
	}
	// el paquete trae su propio servicio con una config de ejemplo y arranca solo al instalar:
	// se queda con el puerto 8388 antes que el nuestro. Se apaga, igual que con dropbear.
	_ = exec.Command("systemctl", "disable", "--now", "shadowsocks-libev").Run()
	pass := randomHex(12)
	dir := "/etc/ltmproto/shadowsocks"
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return sum, err
	}
	passFile := dir + "/password"
	if existing, err := os.ReadFile(passFile); err == nil && len(existing) > 0 {
		pass = string(existing)
	} else {
		_ = os.WriteFile(passFile, []byte(pass), 0o600)
	}
	cfg := fmt.Sprintf(`{
  "server": "0.0.0.0",
  "server_port": %d,
  "password": "%s",
  "method": "chacha20-ietf-poly1305",
  "mode": "tcp_and_udp",
  "fast_open": false
}
`, shadowsocksPort, pass)
	cfgPath := dir + "/config.json"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		return sum, err
	}
	unit := fmt.Sprintf(`[Unit]
Description=Shadowsocks-libev (LTM)
After=network.target

[Service]
Type=simple
ExecStart=/usr/bin/ss-server -c %s
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, cfgPath)
	if err := WriteSystemdUnit("ltm-shadowsocks", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-shadowsocks"); err != nil {
		return sum, err
	}
	sum.Add("Shadowsocks  puerto %d  password %s  método chacha20-ietf-poly1305", shadowsocksPort, pass)
	return sum, nil
}
