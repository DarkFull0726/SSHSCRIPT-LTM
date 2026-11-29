package install

import (
	"fmt"
	"os"
	"os/exec"
)

const (
	slowdnsBin  = "/usr/local/bin/ltm-dnstt-server"
	slowdnsDir  = "/etc/ltmproto/slowdns"
	slowdnsPort = 5300
)

func init() {
	Register(Protocol{Name: "slowdns", Install: installSlowDNS})
}

func installSlowDNS(opts Options) (Summary, error) {
	var sum Summary
	if err := os.MkdirAll(slowdnsDir, 0o700); err != nil {
		return sum, err
	}
	if err := EnsureAsset("dnstt-server", slowdnsBin, 0o755); err != nil {
		return sum, fmt.Errorf("slowdns: %w", err)
	}

	privKey := slowdnsDir + "/server.key"
	pubKey := slowdnsDir + "/server.pub"
	if _, err := os.Stat(privKey); err != nil {
		if out, err := exec.Command(slowdnsBin, "-gen-key", "-privkey-file", privKey, "-pubkey-file", pubKey).CombinedOutput(); err != nil {
			return sum, fmt.Errorf("slowdns: generando llaves: %v: %s", err, string(out))
		}
	}
	pub, _ := os.ReadFile(pubKey)

	domain := opts.Domain
	note := ""
	if domain == "" {
		// SlowDNS necesita SÍ o SÍ un dominio con un registro NS apuntando a este servidor: sin eso
		// no hay forma de que lleguen las consultas DNS. Se instala y arranca igual (para que
		// "install --all" no se detenga preguntando), pero no sirve de nada hasta agregar el dominio.
		domain = "cambia-este-dominio.invalid"
		note = "  FALTA: agrega un registro NS de un (sub)dominio tuyo apuntando a este servidor, y reinstala con --domain tu.dominio.com"
	}

	unit := fmt.Sprintf(`[Unit]
Description=SlowDNS (LTM)
After=network.target

[Service]
Type=simple
ExecStart=%s -udp :%d -privkey-file %s %s 127.0.0.1:22
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, slowdnsBin, slowdnsPort, privKey, domain)
	if err := WriteSystemdUnit("ltm-slowdns", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-slowdns"); err != nil {
		return sum, err
	}

	sum.Add("SlowDNS  puerto UDP %d  dominio %s  pubkey %s%s", slowdnsPort, domain, string(pub), note)
	return sum, nil
}
