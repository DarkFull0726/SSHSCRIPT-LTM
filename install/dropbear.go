package install

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const dropbearPort = 445

func init() {
	Register(Protocol{Name: "dropbear", Install: installDropbear})
}

func installDropbear(opts Options) (Summary, error) {
	var sum Summary
	if err := exec.Command("apt-get", "install", "-y", "-qq", "dropbear-bin").Run(); err != nil {
		if err2 := exec.Command("apt-get", "install", "-y", "-qq", "dropbear").Run(); err2 != nil {
			return sum, fmt.Errorf("dropbear: instalando paquete: %w / %w", err, err2)
		}
	}
	// el paquete trae su propio servicio "dropbear" (NO_START=1 por defecto, pero no hay que confiar
	// en eso): se apaga explícito para que solo quede nuestro ltm-dropbear, con su propio puerto.
	_ = exec.Command("systemctl", "disable", "--now", "dropbear").Run()

	// Dropbear solo deja entrar a usuarios cuyo shell figura en /etc/shells; las cuentas de túnel usan
	// /usr/sbin/nologin (ver users.go), que normalmente NO está ahí: sin esto rechaza contraseñas correctas.
	if err := ensureShellListed("/usr/sbin/nologin"); err != nil {
		return sum, fmt.Errorf("dropbear: /etc/shells: %w", err)
	}

	keyDir := "/etc/ltmproto/dropbear"
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return sum, err
	}
	for _, t := range []string{"rsa", "ecdsa"} {
		kf := fmt.Sprintf("%s/dropbear_%s_host_key", keyDir, t)
		if _, err := os.Stat(kf); err != nil {
			if out, err := exec.Command("dropbearkey", "-t", t, "-f", kf).CombinedOutput(); err != nil {
				return sum, fmt.Errorf("dropbear: llave %s: %v: %s", t, err, string(out))
			}
		}
	}
	unit := fmt.Sprintf(`[Unit]
Description=Dropbear SSH (LTM)
After=network.target

[Service]
Type=simple
ExecStart=/usr/sbin/dropbear -F -p %d -r %s/dropbear_rsa_host_key -r %s/dropbear_ecdsa_host_key
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, dropbearPort, keyDir, keyDir)
	if err := WriteSystemdUnit("ltm-dropbear", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-dropbear"); err != nil {
		return sum, err
	}
	sum.Add("Dropbear SSH  puerto %d", dropbearPort)
	return sum, nil
}

// ensureShellListed agrega shell a /etc/shells si no está (idempotente).
func ensureShellListed(shell string) error {
	raw, err := os.ReadFile("/etc/shells")
	if err != nil {
		return err
	}
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(l) == shell {
			return nil
		}
	}
	f, err := os.OpenFile("/etc/shells", os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		_, _ = f.WriteString("\n")
	}
	_, err = f.WriteString(shell + "\n")
	return err
}
