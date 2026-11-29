package install

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

type wgBackend struct{}

var wgIPRe = regexp.MustCompile(`10\.66\.66\.(\d{1,3})/32`)

const wgClientsDir = "/etc/wireguard/clients"

// nextWGIP devuelve la primera IP 10.66.66.N libre (N de 2 a 254) dado el texto de la config.
// Función pura para poder probarla sin WireGuard instalado.
func nextWGIP(conf string) (string, error) {
	used := map[int]bool{1: true}
	for _, m := range wgIPRe.FindAllStringSubmatch(conf, -1) {
		var n int
		fmt.Sscanf(m[1], "%d", &n)
		used[n] = true
	}
	for n := 2; n <= 254; n++ {
		if !used[n] {
			return fmt.Sprintf("10.66.66.%d", n), nil
		}
	}
	return "", fmt.Errorf("no quedan IPs libres en 10.66.66.0/24")
}

// removeWGPeer quita de la config el bloque [Peer] marcado con "# ltmproto:<name>".
func removeWGPeer(conf, name string) string {
	lines := strings.Split(conf, "\n")
	var out []string
	skip := false
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if strings.TrimSpace(l) == "[Peer]" && i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "# ltmproto:"+name {
			skip = true
			continue
		}
		if skip {
			if strings.HasPrefix(strings.TrimSpace(l), "[") {
				skip = false
			} else {
				continue
			}
		}
		out = append(out, l)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}

func wgOut(args ...string) (string, error) {
	out, err := exec.Command(args[0], args[1:]...).Output()
	return strings.TrimSpace(string(out)), err
}

func (wgBackend) add(u *User, secret string) ([]string, error) {
	confPath := fmt.Sprintf("%s/%s.conf", wgDir, wgIface)
	raw, err := os.ReadFile(confPath)
	if err != nil {
		return nil, fmt.Errorf("WireGuard no está instalado (corre: ltmproto install --only wireguard)")
	}
	ip, err := nextWGIP(string(raw))
	if err != nil {
		return nil, err
	}
	priv, pub, err := wgKeyPair()
	if err != nil {
		return nil, fmt.Errorf("generando llaves del cliente: %w", err)
	}
	srvPub, err := wgOut("wg", "show", wgIface, "public-key")
	if err != nil {
		return nil, fmt.Errorf("leyendo la llave pública del servidor (¿está activo %s?): %w", wgIface, err)
	}
	// 1) en caliente, sin cortar a nadie
	if err := run("wg", "set", wgIface, "peer", pub, "allowed-ips", ip+"/32"); err != nil {
		return nil, err
	}
	// 2) persistente, para que sobreviva a un reinicio
	block := fmt.Sprintf("\n[Peer]\n# ltmproto:%s\nPublicKey = %s\nAllowedIPs = %s/32\n", u.Name, pub, ip)
	f, err := os.OpenFile(confPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		_ = run("wg", "set", wgIface, "peer", pub, "remove")
		return nil, err
	}
	_, werr := f.WriteString(block)
	f.Close()
	if werr != nil {
		_ = run("wg", "set", wgIface, "peer", pub, "remove")
		return nil, werr
	}
	u.Extra["ip"] = ip
	u.Extra["public_key"] = pub

	host := hostOrIP()
	clientConf := fmt.Sprintf(`[Interface]
PrivateKey = %s
Address = %s/32
DNS = 1.1.1.1

[Peer]
PublicKey = %s
Endpoint = %s:%d
AllowedIPs = 0.0.0.0/0
PersistentKeepalive = 25
`, priv, ip, srvPub, host, wgPort)
	if err := os.MkdirAll(wgClientsDir, 0o700); err == nil {
		_ = os.WriteFile(fmt.Sprintf("%s/%s.conf", wgClientsDir, u.Name), []byte(clientConf), 0o600)
	}
	return []string{
		fmt.Sprintf("WireGuard  IP %s  (config guardada en %s/%s.conf, importa ese archivo en la app de WireGuard)", ip, wgClientsDir, u.Name),
		"--- inicio config cliente ---",
		strings.TrimRight(clientConf, "\n"),
		"--- fin config cliente ---",
	}, nil
}

func (wgBackend) del(u User) error {
	if pub := u.Extra["public_key"]; pub != "" {
		_ = exec.Command("wg", "set", wgIface, "peer", pub, "remove").Run()
	}
	confPath := fmt.Sprintf("%s/%s.conf", wgDir, wgIface)
	if raw, err := os.ReadFile(confPath); err == nil {
		if err := os.WriteFile(confPath, []byte(removeWGPeer(string(raw), u.Name)), 0o600); err != nil {
			return err
		}
	}
	_ = os.Remove(fmt.Sprintf("%s/%s.conf", wgClientsDir, u.Name))
	return nil
}

func (wgBackend) renew(User) error { return nil }
