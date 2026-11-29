package install

import (
	"fmt"
	"os"
	"os/exec"
)

const stunnelPort = 444 // no 443: ahí ya queda Trojan (xray.go) si se instala en la misma pasada

func init() {
	Register(Protocol{Name: "stunnel", Install: installStunnel})
}

func installStunnel(opts Options) (Summary, error) {
	var sum Summary
	if err := exec.Command("apt-get", "install", "-y", "-qq", "stunnel4").Run(); err != nil {
		return sum, fmt.Errorf("stunnel: instalando paquete: %w", err)
	}
	certPath := "/etc/stunnel/stunnel.pem"
	if _, err := os.Stat(certPath); err != nil {
		cn := opts.Domain
		if cn == "" {
			cn = opts.ServerIP
		}
		crt, key := "/etc/stunnel/stunnel.crt", "/etc/stunnel/stunnel.key"
		if err := genSelfSignedCert(crt, key, cn); err != nil {
			return sum, fmt.Errorf("stunnel cert: %w", err)
		}
		c, _ := os.ReadFile(crt)
		k, _ := os.ReadFile(key)
		if err := os.WriteFile(certPath, append(c, k...), 0o600); err != nil {
			return sum, err
		}
	}
	conf := fmt.Sprintf(`pid = /var/run/stunnel4/stunnel.pid
cert = %s
socket = a:SO_REUSEADDR=1
[ssh]
accept = %d
connect = 127.0.0.1:22
`, certPath, stunnelPort)
	if err := os.WriteFile("/etc/stunnel/stunnel.conf", []byte(conf), 0o644); err != nil {
		return sum, err
	}
	_ = exec.Command("sed", "-i", "s/ENABLED=0/ENABLED=1/", "/etc/default/stunnel4").Run()
	if err := EnableStart("stunnel4"); err != nil {
		return sum, err
	}
	sum.Add("Stunnel (SSL/TLS)  puerto %d -> local 127.0.0.1:22", stunnelPort)
	return sum, nil
}
