package install

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	wgIface  = "wg0"
	wgPort   = 51820
	wgSubnet = "10.66.66.1/24"
	wgDir    = "/etc/wireguard"
)

func init() {
	Register(Protocol{Name: "wireguard", Install: installWireGuard})
}

func wgKeyPair() (priv, pub string, err error) {
	privOut, err := exec.Command("wg", "genkey").Output()
	if err != nil {
		return "", "", err
	}
	priv = strings.TrimSpace(string(privOut))
	cmd := exec.Command("wg", "pubkey")
	cmd.Stdin = strings.NewReader(priv)
	pubOut, err := cmd.Output()
	if err != nil {
		return "", "", err
	}
	return priv, strings.TrimSpace(string(pubOut)), nil
}

func defaultIface() string {
	out, _ := exec.Command("sh", "-c", "ip -4 route ls | grep default | grep -Po '(?<=dev )(\\S+)' | head -1").Output()
	s := strings.TrimSpace(string(out))
	if s == "" {
		return "eth0"
	}
	return s
}

func installWireGuard(opts Options) (Summary, error) {
	var sum Summary
	if out, err := exec.Command("modprobe", "wireguard").CombinedOutput(); err != nil {
		// sin el módulo del kernel, wireguard-tools trae wireguard-go (más lento, pero funciona en
		// kernels viejos o contenedores); se sigue igual, solo se avisa.
		sum.Add("Aviso: el módulo wireguard del kernel no cargó (%s); si falla al arrancar, instala el kernel genérico de tu distro o usa wireguard-go.", strings.TrimSpace(string(out)))
	}
	if err := exec.Command("apt-get", "install", "-y", "-qq", "wireguard", "wireguard-tools").Run(); err != nil {
		return sum, fmt.Errorf("wireguard: instalando paquete: %w", err)
	}
	if err := os.MkdirAll(wgDir, 0o700); err != nil {
		return sum, err
	}

	confPath := fmt.Sprintf("%s/%s.conf", wgDir, wgIface)
	if _, err := os.Stat(confPath); err == nil {
		// ya instalado antes: no regenerar llaves (invalidaría a todos los clientes existentes)
		if err := EnableStart("wg-quick@" + wgIface); err != nil {
			return sum, err
		}
		sum.Add("WireGuard  ya estaba instalado (puerto UDP %d); usa 'ltmproto user add --proto wireguard' para clientes nuevos.", wgPort)
		return sum, nil
	}

	srvPriv, srvPub, err := wgKeyPair()
	if err != nil {
		return sum, fmt.Errorf("wireguard: generando llave del servidor: %w", err)
	}
	cliPriv, cliPub, err := wgKeyPair()
	if err != nil {
		return sum, fmt.Errorf("wireguard: generando llave del primer cliente: %w", err)
	}
	iface := defaultIface()

	srvConf := fmt.Sprintf(`[Interface]
Address = %s
ListenPort = %d
PrivateKey = %s
PostUp = iptables -t nat -A POSTROUTING -o %s -j MASQUERADE
PostDown = iptables -t nat -D POSTROUTING -o %s -j MASQUERADE

[Peer]
PublicKey = %s
AllowedIPs = 10.66.66.2/32
`, wgSubnet, wgPort, srvPriv, iface, iface, cliPub)
	if err := os.WriteFile(confPath, []byte(srvConf), 0o600); err != nil {
		return sum, err
	}
	_ = os.WriteFile(wgDir+"/client1.key", []byte(cliPriv), 0o600)

	if err := exec.Command("sh", "-c", "echo 1 > /proc/sys/net/ipv4/ip_forward").Run(); err != nil {
		return sum, fmt.Errorf("wireguard: ip_forward: %w", err)
	}
	_ = os.WriteFile("/etc/sysctl.d/99-ltm-wireguard.conf", []byte("net.ipv4.ip_forward=1\n"), 0o644)

	if err := EnableStart("wg-quick@" + wgIface); err != nil {
		return sum, err
	}

	host := opts.Domain
	if host == "" {
		host = opts.ServerIP
	}
	clientConf := fmt.Sprintf(`[Interface]
PrivateKey = %s
Address = 10.66.66.2/32
DNS = 1.1.1.1

[Peer]
PublicKey = %s
Endpoint = %s:%d
AllowedIPs = 0.0.0.0/0
PersistentKeepalive = 25
`, cliPriv, srvPub, host, wgPort)
	clientPath := wgDir + "/client1.conf"
	_ = os.WriteFile(clientPath, []byte(clientConf), 0o600)

	sum.Add("WireGuard  puerto UDP %d  config del primer cliente en %s (cópiala al teléfono/PC, es la que importa la app de WireGuard)", wgPort, clientPath)
	return sum, nil
}
