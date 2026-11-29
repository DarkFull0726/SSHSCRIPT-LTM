package install

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Meta describe qué deja instalado cada protocolo, para poder mostrar su estado y desinstalarlo
// sin que cada módulo tenga que repetir esa lógica.
type Meta struct {
	Services []string // unidades systemd (sin ".service")
	Units    []string // archivos .service propios que se borran al desinstalar (los de paquetes apt no)
	Dirs     []string // carpetas de configuración propias
	Bins     []string // binarios propios
	Packages []string // paquetes apt que instaló este módulo (se purgan solo con --purge)
	Port     string   // texto corto para `status`
}

var metaTable = map[string]Meta{
	"wsproxy":     {Services: []string{"ltm-ws"}, Units: []string{"ltm-ws"}, Dirs: []string{"/etc/ltmproto/ws"}, Port: "tcp 80"},
	"xray":        {Services: []string{"ltm-xray"}, Units: []string{"ltm-xray"}, Dirs: []string{xrayDir}, Bins: []string{xrayBin}, Port: "tcp 2083 (REALITY), 443 (Trojan); 8883/8443 detrás del WS"},
	"hysteria2":   {Services: []string{"ltm-hysteria2"}, Units: []string{"ltm-hysteria2"}, Dirs: []string{hysteria2Dir}, Bins: []string{hysteria2Bin}, Port: fmt.Sprintf("udp %d", hysteria2Port)},
	"tuic":        {Services: []string{"ltm-tuic"}, Units: []string{"ltm-tuic"}, Dirs: []string{tuicDir}, Bins: []string{tuicBin}, Port: fmt.Sprintf("udp %d", tuicPort)},
	"wireguard":   {Services: []string{"wg-quick@wg0"}, Dirs: []string{}, Packages: []string{"wireguard", "wireguard-tools"}, Port: fmt.Sprintf("udp %d", wgPort)},
	"zivpn":       {Services: []string{"ltm-zivpn"}, Units: []string{"ltm-zivpn"}, Dirs: []string{zivpnDir}, Bins: []string{zivpnBin}, Port: fmt.Sprintf("udp %d", zivpnPort)},
	"badvpn":      {Services: []string{"ltm-badvpn"}, Units: []string{"ltm-badvpn"}, Bins: []string{badvpnBin}, Port: fmt.Sprintf("tcp 127.0.0.1:%d", badvpnPort)},
	"slowdns":     {Services: []string{"ltm-slowdns"}, Units: []string{"ltm-slowdns"}, Dirs: []string{slowdnsDir}, Bins: []string{slowdnsBin}, Port: fmt.Sprintf("udp %d", slowdnsPort)},
	"bhttpx":      {Services: []string{"ltm-bhttpx"}, Units: []string{"ltm-bhttpx"}, Dirs: []string{bhttpxDir}, Bins: []string{bhttpxBin}, Port: fmt.Sprintf("tcp 127.0.0.1:%d", bhttpxPort)},
	"hcr":         {Services: []string{"ltm-hcr", "ltm-hcrmux"}, Units: []string{"ltm-hcr", "ltm-hcrmux"}, Bins: []string{hcrServerBin, hcrmuxBin}, Port: fmt.Sprintf("tcp %d", hcrmuxPort)},
	"stunnel":     {Services: []string{"stunnel4"}, Packages: []string{"stunnel4"}, Port: fmt.Sprintf("tcp %d", stunnelPort)},
	"dropbear":    {Services: []string{"ltm-dropbear"}, Units: []string{"ltm-dropbear"}, Dirs: []string{"/etc/ltmproto/dropbear"}, Packages: []string{"dropbear-bin"}, Port: fmt.Sprintf("tcp %d", dropbearPort)},
	"shadowsocks": {Services: []string{"ltm-shadowsocks"}, Units: []string{"ltm-shadowsocks"}, Dirs: []string{"/etc/ltmproto/shadowsocks"}, Packages: []string{"shadowsocks-libev"}, Port: fmt.Sprintf("tcp+udp %d", shadowsocksPort)},
}

// MetaOf devuelve los metadatos de un protocolo (ok=false si no existe).
func MetaOf(name string) (Meta, bool) { m, ok := metaTable[name]; return m, ok }

// ServiceState devuelve "active", "inactive", "failed"... o "no instalado" si no existe la unidad.
// Se usa LoadState (no list-unit-files): las unidades-plantilla como wg-quick@wg0 no salen en esa lista.
func ServiceState(svc string) string {
	out, _ := exec.Command("systemctl", "show", "-p", "LoadState", "--value", svc+".service").Output()
	if strings.TrimSpace(string(out)) != "loaded" {
		return "no instalado"
	}
	st, _ := exec.Command("systemctl", "is-active", svc).Output()
	s := strings.TrimSpace(string(st))
	if s == "" {
		return "desconocido"
	}
	return s
}

// PortText describe los puertos REALES de un protocolo (los que quedaron al instalar con --port).
func PortText(name string) string {
	switch name {
	case "wsproxy":
		if ents, err := os.ReadDir("/etc/ltmproto/ws"); err == nil {
			for _, e := range ents {
				if raw, err := os.ReadFile("/etc/ltmproto/ws/" + e.Name()); err == nil {
					var c struct{ Listen string `json:"listen"` }
					if json.Unmarshal(raw, &c) == nil && c.Listen != "" {
						return "tcp " + c.Listen
					}
				}
			}
		}
	case "xray":
		if m, err := LoadXrayMeta(); err == nil && m.RealityPort > 0 {
			return fmt.Sprintf("tcp %d (REALITY), %d (Trojan); %d/%d detrás del WS", m.RealityPort, m.TrojanPort, m.VLESSPort, m.VMessPort)
		}
	}
	return metaTable[name].Port
}

// ProtocolState resume un protocolo: "activo", "parcial", "caído" o "no instalado".
func ProtocolState(name string) string {
	m, ok := metaTable[name]
	if !ok {
		return "desconocido"
	}
	active, missing := 0, 0
	for _, s := range m.Services {
		switch ServiceState(s) {
		case "active":
			active++
		case "no instalado":
			missing++
		}
	}
	switch {
	case missing == len(m.Services):
		return "no instalado"
	case active == len(m.Services):
		return "activo"
	case active > 0:
		return "parcial"
	default:
		return "caído"
	}
}

// Uninstall detiene y borra lo que instaló un protocolo. Con purge también quita los paquetes apt
// (por defecto NO: pudieron estar instalados antes por otra razón).
func Uninstall(name string, purge bool) error {
	m, ok := metaTable[name]
	if !ok {
		return fmt.Errorf("protocolo desconocido: %s", name)
	}
	// primero PARAR y después deshabilitar, por separado: con "disable --now" un servicio SysV como
	// stunnel4 podía quedar corriendo (y con el purge, sin unidad en disco para pararlo después).
	for _, s := range m.Services {
		_ = exec.Command("systemctl", "stop", s).Run()
		_ = exec.Command("systemctl", "disable", s).Run()
	}
	for _, u := range m.Units {
		_ = os.Remove("/etc/systemd/system/" + u + ".service")
	}
	for _, d := range m.Dirs {
		if d != "" && strings.HasPrefix(d, "/etc/ltmproto/") {
			_ = os.RemoveAll(d)
		}
	}
	for _, b := range m.Bins {
		_ = os.Remove(b)
	}
	if name == "wireguard" {
		_ = os.Remove(wgDir + "/" + wgIface + ".conf")
	}
	if name == "stunnel" {
		_ = os.Remove("/etc/stunnel/stunnel.conf")
	}
	if purge && len(m.Packages) > 0 {
		args := append([]string{"purge", "-y", "-qq"}, m.Packages...)
		_ = exec.Command("apt-get", args...).Run()
	}
	return exec.Command("systemctl", "daemon-reload").Run()
}
