package install

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Gestión de usuarios compartida entre protocolos: una sola lista (/etc/ltmproto/users.json) con
// nombre, protocolo y fecha de vencimiento, y un "backend" por protocolo que sabe crear/borrar la
// cuenta de verdad (usuario del sistema, cliente en la config de Xray, contraseña de ZIVPN, peer de
// WireGuard). Nada se ejecuta por shell: todo con listas de argumentos, y los nombres se validan.

const (
	usersFile = "/etc/ltmproto/users.json"
	usersLock = "/etc/ltmproto/users.lock"
	hostFile  = "/etc/ltmproto/server.json"
)

// Protos son los tipos de cuenta que se pueden crear.
var Protos = []string{"ssh", "xray-reality", "xray-vless", "xray-vmess", "xray-trojan", "zivpn", "wireguard"}

var (
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,31}$`)
	passRe = regexp.MustCompile(`^[A-Za-z0-9._@#%+=-]{6,64}$`)
)

type User struct {
	Name    string            `json:"name"`
	Proto   string            `json:"proto"`
	Created string            `json:"created"`
	Expires string            `json:"expires"` // YYYY-MM-DD, válida hasta ese día inclusive
	Extra   map[string]string `json:"extra,omitempty"`
}

const dateLayout = "2006-01-02"

func expiryFromNow(days int, now time.Time) string {
	return now.UTC().AddDate(0, 0, days).Format(dateLayout)
}

// IsExpired: vence "después" de su fecha (la cuenta sirve todo el último día).
func IsExpired(expires string, now time.Time) bool {
	t, err := time.Parse(dateLayout, expires)
	if err != nil {
		return false // fecha ilegible: nunca se borra solo
	}
	return now.UTC().Format(dateLayout) > t.Format(dateLayout)
}

func validProto(p string) bool {
	for _, x := range Protos {
		if x == p {
			return true
		}
	}
	return false
}

// SaveHost guarda el host (dominio o IP) con el que se arman los enlaces de cliente.
func SaveHost(host string) error {
	if err := os.MkdirAll("/etc/ltmproto", 0o755); err != nil {
		return err
	}
	raw, _ := json.Marshal(map[string]string{"host": host})
	return os.WriteFile(hostFile, raw, 0o644)
}

// LoadHost devuelve el host guardado ("" si no hay).
func LoadHost() string {
	raw, err := os.ReadFile(hostFile)
	if err != nil {
		return ""
	}
	var m map[string]string
	_ = json.Unmarshal(raw, &m)
	return m["host"]
}

func withLock(fn func() error) error {
	if err := os.MkdirAll("/etc/ltmproto", 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(usersLock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}

func loadUsers() ([]User, error) {
	raw, err := os.ReadFile(usersFile)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var us []User
	if err := json.Unmarshal(raw, &us); err != nil {
		return nil, fmt.Errorf("%s dañado: %w", usersFile, err)
	}
	return us, nil
}

func saveUsers(us []User) error {
	sort.Slice(us, func(i, j int) bool { return us[i].Name < us[j].Name })
	raw, _ := json.MarshalIndent(us, "", "  ")
	tmp := usersFile + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, usersFile)
}

// ListUsers devuelve todas las cuentas ordenadas por nombre.
func ListUsers() ([]User, error) {
	var out []User
	err := withLock(func() error { var e error; out, e = loadUsers(); return e })
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, err
}

type backend interface {
	add(u *User, secret string) ([]string, error) // devuelve líneas de conexión para mostrar
	del(u User) error
	renew(u User) error
}

func backendFor(proto string) backend {
	switch proto {
	case "ssh":
		return sshBackend{}
	case "xray-reality":
		return xrayBackend{tag: TagVLESSReal}
	case "xray-vless":
		return xrayBackend{tag: TagVLESSXHTTP}
	case "xray-vmess":
		return xrayBackend{tag: TagVMess}
	case "xray-trojan":
		return xrayBackend{tag: TagTrojan}
	case "zivpn":
		return zivBackend{}
	case "wireguard":
		return wgBackend{}
	}
	return nil
}

// AddUser crea la cuenta en el protocolo y la anota. password "" = se genera una.
func AddUser(proto, name string, days int, password string) (User, []string, error) {
	var u User
	var lines []string
	if !validProto(proto) {
		return u, nil, fmt.Errorf("protocolo inválido %q (usa: %s)", proto, strings.Join(Protos, ", "))
	}
	if !nameRe.MatchString(name) {
		return u, nil, fmt.Errorf("nombre inválido: usa 3-32 caracteres, minúsculas, números, - o _, empezando por letra")
	}
	if days < 1 || days > 3650 {
		return u, nil, fmt.Errorf("los días deben estar entre 1 y 3650")
	}
	if password != "" && !passRe.MatchString(password) {
		return u, nil, fmt.Errorf("contraseña inválida: 6-64 caracteres entre letras, números y . _ @ # %% + = -")
	}
	if password == "" {
		password = randomHex(6)
	}
	err := withLock(func() error {
		us, err := loadUsers()
		if err != nil {
			return err
		}
		for _, x := range us {
			if x.Name == name {
				return fmt.Errorf("ya existe una cuenta llamada %q (%s)", name, x.Proto)
			}
		}
		now := time.Now()
		u = User{Name: name, Proto: proto, Created: now.UTC().Format(dateLayout), Expires: expiryFromNow(days, now), Extra: map[string]string{}}
		b := backendFor(proto)
		if lines, err = b.add(&u, password); err != nil {
			return err
		}
		us = append(us, u)
		if err := saveUsers(us); err != nil {
			_ = b.del(u) // no dejar una cuenta real sin anotar
			return err
		}
		return nil
	})
	return u, lines, err
}

// DeleteUser borra la cuenta del protocolo y de la lista.
func DeleteUser(name string) error {
	return withLock(func() error {
		us, err := loadUsers()
		if err != nil {
			return err
		}
		for i, x := range us {
			if x.Name == name {
				if err := backendFor(x.Proto).del(x); err != nil {
					return err
				}
				return saveUsers(append(us[:i], us[i+1:]...))
			}
		}
		return fmt.Errorf("no existe la cuenta %q", name)
	})
}

// RenewUser suma días a partir de hoy (o del vencimiento, si todavía no venció).
func RenewUser(name string, days int) (string, error) {
	if days < 1 || days > 3650 {
		return "", fmt.Errorf("los días deben estar entre 1 y 3650")
	}
	var newExp string
	err := withLock(func() error {
		us, err := loadUsers()
		if err != nil {
			return err
		}
		for i := range us {
			if us[i].Name != name {
				continue
			}
			base := time.Now().UTC()
			if t, e := time.Parse(dateLayout, us[i].Expires); e == nil && t.After(base) {
				base = t
			}
			us[i].Expires = base.AddDate(0, 0, days).Format(dateLayout)
			if err := backendFor(us[i].Proto).renew(us[i]); err != nil {
				return err
			}
			newExp = us[i].Expires
			return saveUsers(us)
		}
		return fmt.Errorf("no existe la cuenta %q", name)
	})
	return newExp, err
}

// CleanupExpired borra todas las cuentas vencidas (la corre un temporizador cada hora).
func CleanupExpired() ([]string, error) {
	var removed []string
	err := withLock(func() error {
		us, err := loadUsers()
		if err != nil {
			return err
		}
		keep := us[:0:0]
		var firstErr error
		for _, x := range us {
			if !IsExpired(x.Expires, time.Now()) {
				keep = append(keep, x)
				continue
			}
			if err := backendFor(x.Proto).del(x); err != nil {
				// si no se pudo borrar de verdad, se deja anotada para reintentar en la próxima corrida
				keep = append(keep, x)
				if firstErr == nil {
					firstErr = fmt.Errorf("borrando %s: %w", x.Name, err)
				}
				continue
			}
			removed = append(removed, x.Name)
		}
		if len(removed) > 0 {
			if err := saveUsers(keep); err != nil {
				return err
			}
		}
		return firstErr
	})
	return removed, err
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// wsPortText devuelve el puerto real del proxy WS (el que quedó al instalar, puede no ser el 80).
func wsPortText() string {
	t := PortText("wsproxy") // "tcp 0.0.0.0:8081"
	if i := strings.LastIndex(t, ":"); i >= 0 {
		return t[i+1:]
	}
	return "80"
}

func hostOrIP() string {
	if h := LoadHost(); h != "" {
		return h
	}
	return "TU_SERVIDOR"
}

// ── SSH ──────────────────────────────────────────────────────────────────────

type sshBackend struct{}

func sshExpiry(expires string) string {
	t, err := time.Parse(dateLayout, expires)
	if err != nil {
		return expires
	}
	// useradd -e desactiva la cuenta EN esa fecha; nuestro vencimiento es inclusivo, así que +1 día.
	return t.AddDate(0, 0, 1).Format(dateLayout)
}

func (sshBackend) add(u *User, secret string) ([]string, error) {
	if exec.Command("id", "-u", u.Name).Run() == nil {
		return nil, fmt.Errorf("ya hay un usuario del sistema llamado %q: elige otro nombre", u.Name)
	}
	if err := run("useradd", "-M", "-s", "/usr/sbin/nologin", "-e", sshExpiry(u.Expires), u.Name); err != nil {
		return nil, err
	}
	cmd := exec.Command("chpasswd")
	cmd.Stdin = strings.NewReader(u.Name + ":" + secret + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = run("userdel", "-f", u.Name)
		return nil, fmt.Errorf("chpasswd: %v: %s", err, strings.TrimSpace(string(out)))
	}
	h := hostOrIP()
	lines := []string{fmt.Sprintf("SSH directo:  %s:22@%s:%s", h, u.Name, secret)}
	if ProtocolState("wsproxy") == "activo" {
		lines = append(lines, fmt.Sprintf("WebSocket:    %s:%s@%s:%s   (cabecera X-Real-Host: 127.0.0.1:22 si hace falta)", h, wsPortText(), u.Name, secret))
	}
	if ProtocolState("stunnel") == "activo" {
		lines = append(lines, fmt.Sprintf("SSL/TLS:      %s:%d@%s:%s", h, stunnelPort, u.Name, secret))
	}
	if ProtocolState("dropbear") == "activo" {
		lines = append(lines, fmt.Sprintf("Dropbear:     %s:%d@%s:%s", h, dropbearPort, u.Name, secret))
	}
	if ProtocolState("badvpn") == "activo" {
		lines = append(lines, fmt.Sprintf("BadVPN UDPGW: 127.0.0.1:%d (se configura en el cliente SSH)", badvpnPort))
	}
	return lines, nil
}

func (sshBackend) del(u User) error {
	_ = exec.Command("pkill", "-KILL", "-u", u.Name).Run() // sesiones abiertas
	if exec.Command("id", "-u", u.Name).Run() != nil {
		return nil // ya no existe: nada que hacer
	}
	return run("userdel", "-f", u.Name)
}

func (sshBackend) renew(u User) error {
	return run("chage", "-E", sshExpiry(u.Expires), u.Name)
}

// ── Xray ─────────────────────────────────────────────────────────────────────

type xrayBackend struct{ tag string }

// editXray carga la config, aplica fn, la valida con `xray -test` sobre un archivo temporal y solo
// entonces la reemplaza y reinicia. Si algo falla, la config original queda intacta.
func editXray(fn func(inbounds []any) error) error {
	raw, err := os.ReadFile(xrayConfigFile)
	if err != nil {
		return fmt.Errorf("Xray no está instalado (corre: ltmproto install --only xray)")
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	inbounds, _ := cfg["inbounds"].([]any)
	if err := fn(inbounds); err != nil {
		return err
	}
	out, _ := json.MarshalIndent(cfg, "", "  ")
	tmp := strings.TrimSuffix(xrayConfigFile, ".json") + ".new.json" // Xray decide el formato por la extensión
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if o, err := exec.Command(xrayBin, "run", "-test", "-c", tmp).CombinedOutput(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("la configuración nueva no pasó la prueba de Xray (no se aplicó nada): %s", strings.TrimSpace(string(o)))
	}
	if err := os.Rename(tmp, xrayConfigFile); err != nil {
		return err
	}
	return EnableStart("ltm-xray")
}

func findInbound(inbounds []any, tag string) map[string]any {
	for _, i := range inbounds {
		if m, ok := i.(map[string]any); ok && m["tag"] == tag {
			return m
		}
	}
	return nil
}

func clientsOf(in map[string]any) []any {
	s, _ := in["settings"].(map[string]any)
	c, _ := s["clients"].([]any)
	return c
}

func setClients(in map[string]any, c []any) {
	s, _ := in["settings"].(map[string]any)
	s["clients"] = c
}

func (b xrayBackend) add(u *User, secret string) ([]string, error) {
	id := uuidv4()
	err := editXray(func(inbounds []any) error {
		in := findInbound(inbounds, b.tag)
		if in == nil {
			return fmt.Errorf("el inbound %q no existe en la config de Xray", b.tag)
		}
		var c map[string]any
		switch b.tag {
		case TagTrojan:
			c = map[string]any{"password": secret, "email": u.Name, "level": 0}
		case TagVMess:
			c = map[string]any{"id": id, "alterId": 0, "email": u.Name}
		case TagVLESSReal:
			c = map[string]any{"id": id, "flow": "xtls-rprx-vision", "email": u.Name, "level": 0}
		default:
			c = map[string]any{"id": id, "email": u.Name, "level": 0}
		}
		setClients(in, append(clientsOf(in), c))
		return nil
	})
	if err != nil {
		return nil, err
	}
	meta, _ := LoadXrayMeta()
	h := hostOrIP()
	if meta.Host != "" {
		h = meta.Host
	}
	switch b.tag {
	case TagTrojan:
		u.Extra["password"] = secret
		return []string{trojanLink(h, orPort(meta.TrojanPort, xrayTRPort), secret, u.Name)}, nil
	case TagVLESSReal:
		u.Extra["uuid"] = id
		return []string{realityLink(meta, h, orPort(meta.RealityPort, xrayRLPort), id, u.Name)}, nil
	case TagVMess:
		u.Extra["uuid"] = id
		return []string{
			fmt.Sprintf("VMess UUID: %s (alterId 0). Entra por el proxy WS (ver `ltmproto status`) con X-Real-Host: 127.0.0.1:%d", id, orPort(meta.VMessPort, xrayVMPort)),
		}, nil
	default:
		u.Extra["uuid"] = id
		return []string{
			fmt.Sprintf("VLESS-XHTTP UUID: %s. Entra por el proxy WS (ver `ltmproto status`) con X-Real-Host: 127.0.0.1:%d", id, orPort(meta.VLESSPort, xrayVXPort)),
		}, nil
	}
}

func (b xrayBackend) del(u User) error {
	return editXray(func(inbounds []any) error {
		in := findInbound(inbounds, b.tag)
		if in == nil {
			return nil
		}
		var keep []any
		for _, c := range clientsOf(in) {
			if m, ok := c.(map[string]any); ok && m["email"] == u.Name {
				continue
			}
			keep = append(keep, c)
		}
		if keep == nil {
			keep = []any{}
		}
		setClients(in, keep)
		return nil
	})
}

func (xrayBackend) renew(User) error { return nil } // Xray no tiene vencimiento propio: lo aplica la limpieza

func orPort(p, def int) int {
	if p > 0 {
		return p
	}
	return def
}

func realityLink(m XrayMeta, host string, port int, id, name string) string {
	q := url.Values{}
	q.Set("encryption", "none")
	q.Set("flow", "xtls-rprx-vision")
	q.Set("security", "reality")
	q.Set("sni", m.SNI)
	q.Set("fp", "chrome")
	q.Set("pbk", m.RealityPK)
	q.Set("sid", m.ShortID)
	q.Set("type", "tcp")
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s", id, host, port, q.Encode(), url.PathEscape(name))
}

func trojanLink(host string, port int, pass, name string) string {
	q := url.Values{}
	q.Set("security", "tls")
	q.Set("sni", host)
	q.Set("allowInsecure", "1") // el certificado es autofirmado salvo que se use un dominio con certificado propio
	q.Set("type", "tcp")
	return fmt.Sprintf("trojan://%s@%s:%d?%s#%s", url.PathEscape(pass), host, port, q.Encode(), url.PathEscape(name))
}

// ── ZIVPN ────────────────────────────────────────────────────────────────────

type zivBackend struct{}

func editZiv(fn func(pw []string) []string) error {
	path := zivpnDir + "/config.json"
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("ZIVPN no está instalado (corre: ltmproto install --only zivpn)")
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	auth, _ := cfg["auth"].(map[string]any)
	var pw []string
	if l, ok := auth["config"].([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok {
				pw = append(pw, s)
			}
		}
	}
	pw = fn(pw)
	if len(pw) == 0 { // nunca dejar la lista vacía: se restituye la contraseña base de la instalación
		if base, err := os.ReadFile(zivpnDir + "/password"); err == nil {
			pw = []string{strings.TrimSpace(string(base))}
		}
	}
	auth["config"] = pw
	out, _ := json.MarshalIndent(cfg, "", "  ")
	tmp := path + ".new"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return EnableStart("ltm-zivpn")
}

func (zivBackend) add(u *User, secret string) ([]string, error) {
	dup := false
	err := editZiv(func(pw []string) []string {
		for _, p := range pw {
			if p == secret {
				dup = true // en ZIVPN la contraseña ES la identidad: dos cuentas iguales se pisarían al borrar una
				return pw
			}
		}
		return append(pw, secret)
	})
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, fmt.Errorf("esa contraseña ya la usa otra cuenta de ZIVPN; elige otra (en ZIVPN la contraseña es la identidad)")
	}
	u.Extra["password"] = secret
	return []string{fmt.Sprintf("ZIVPN  servidor %s  puerto UDP %d  contraseña %s", hostOrIP(), zivpnPort, secret)}, nil
}

func (zivBackend) del(u User) error {
	secret := u.Extra["password"]
	if secret == "" {
		return nil
	}
	return editZiv(func(pw []string) []string {
		var keep []string
		for _, p := range pw {
			if p != secret {
				keep = append(keep, p)
			}
		}
		return keep
	})
}

func (zivBackend) renew(User) error { return nil }
