package install

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	// Version del propio ltmproto (la usa `ltmproto version` y la actualización firmada).
	Version = "0.2.5"

	CoreBin = "/usr/local/bin/ltmproto"
	menuAlias = "/usr/local/bin/menu"
)

// InstallCore deja el binario en su sitio definitivo, crea el alias `menu` (el comando de siempre del
// script viejo) y el temporizador que borra las cuentas vencidas cada hora.
func InstallCore(self string) error {
	abs, err := filepath.EvalSymlinks(self)
	if err != nil {
		abs = self
	}
	if abs != CoreBin {
		if err := copyFileAtomic(abs, CoreBin, 0o755); err != nil {
			return fmt.Errorf("copiando ltmproto a %s: %w", CoreBin, err)
		}
	}
	ensureMenuAlias()
	svc := fmt.Sprintf(`[Unit]
Description=LTM: borrar cuentas vencidas

[Service]
Type=oneshot
ExecStart=%s user cleanup
`, CoreBin)
	tmr := `[Unit]
Description=LTM: borrar cuentas vencidas cada hora

[Timer]
OnBootSec=5min
OnUnitActiveSec=1h
Persistent=true

[Install]
WantedBy=timers.target
`
	if err := os.WriteFile("/etc/systemd/system/ltm-cleanup.service", []byte(svc), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile("/etc/systemd/system/ltm-cleanup.timer", []byte(tmr), 0o644); err != nil {
		return err
	}
	if err := runQuiet("systemctl", "daemon-reload"); err != nil {
		return err
	}
	return runQuiet("systemctl", "enable", "--now", "ltm-cleanup.timer")
}

// ensureMenuAlias crea /usr/local/bin/menu -> ltmproto, salvo que ya exista otra cosa con ese nombre
// (el alias es solo comodidad: nunca se pisa un comando ajeno).
func ensureMenuAlias() {
	if _, err := os.Lstat(menuAlias); err == nil {
		return
	}
	_ = os.Symlink(CoreBin, menuAlias)
}

// UninstallCore quita el temporizador, el alias y el binario.
func UninstallCore() {
	_ = runQuiet("systemctl", "disable", "--now", "ltm-cleanup.timer")
	_ = os.Remove("/etc/systemd/system/ltm-cleanup.timer")
	_ = os.Remove("/etc/systemd/system/ltm-cleanup.service")
	if t, err := os.Readlink(menuAlias); err == nil && t == CoreBin {
		_ = os.Remove(menuAlias)
	}
	_ = runQuiet("systemctl", "daemon-reload")
	_ = os.Remove(CoreBin)
	removeStateIfNoUsers()
}

// removeStateIfNoUsers borra /etc/ltmproto (host guardado, lista de cuentas, candado) SOLO si no queda
// ninguna cuenta anotada: si las hay, se conserva para no perder la única lista de vencimientos.
func removeStateIfNoUsers() {
	us, err := loadUsers()
	if err != nil || len(us) > 0 {
		return
	}
	_ = os.Remove(usersFile)
	_ = os.Remove(usersLock)
	_ = os.Remove(hostFile)
	_ = os.Remove("/etc/ltmproto") // solo si quedó vacía (os.Remove no borra carpetas con contenido)
}

func copyFileAtomic(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
