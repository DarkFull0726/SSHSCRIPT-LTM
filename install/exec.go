package install

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func runQuiet(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = nil
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func nRestarts(name string) int {
	out, _ := exec.Command("systemctl", "show", "-p", "NRestarts", "--value", name).Output()
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}

// EnableStart habilita y arranca un servicio systemd, y confirma que quedó activo DE VERDAD: no basta
// mirar "is-active" una sola vez justo después del restart, porque systemd lo reporta "active" un
// instante aunque el proceso esté a punto de morir (se vio con Xray: 443 ocupado, reinicio en bucle,
// y la primera lectura de is-active cayó justo en una de las ventanas "active" entre reintentos).
// Aquí se espera un poco y se exige que, pasado ese tiempo, siga activo Y que no haya sumado más
// reinicios en el camino (si subió el contador, está en bucle, aunque en ese instante diga "active").
func EnableStart(name string) error {
	if err := runQuiet("systemctl", "enable", name); err != nil {
		return fmt.Errorf("enable %s: %w", name, err)
	}
	if err := runQuiet("systemctl", "restart", name); err != nil {
		return fmt.Errorf("restart %s: %w", name, err)
	}
	time.Sleep(600 * time.Millisecond)
	r0 := nRestarts(name)
	time.Sleep(2 * time.Second)
	out, _ := exec.Command("systemctl", "is-active", name).Output()
	active := strings.TrimSpace(string(out)) == "active"
	r1 := nRestarts(name)
	if !active || r1 > r0 {
		return fmt.Errorf("%s no quedó estable (se reinició solo durante la verificación; mira: journalctl -u %s)", name, name)
	}
	return nil
}

// AptUpdate refresca la lista de paquetes una vez (en un VPS recién creado `apt-get install` falla
// sin esto). Si no hay red o falla, se sigue igual: cada módulo reporta su propio error.
func AptUpdate() {
	cmd := exec.Command("apt-get", "update", "-qq")
	cmd.Stderr = os.Stderr
	_ = cmd.Run()
}
