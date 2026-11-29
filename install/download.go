// Paquete install: piezas comunes para instalar cada protocolo: descargar un binario verificando su
// hash, escribir un servicio systemd, y dejar todo en /etc/ltmproto/<protocolo>/.
//
// Nota sobre el hash: lo fijamos nosotros mismos (lo calculamos al elegir la versión), porque varios
// proyectos (Hysteria2 entre ellos) no publican un checksum junto al binario en GitHub. Esto protege
// contra una descarga corrupta o un espejo distinto al oficial; NO protege contra que alguien comprometa
// la propia cuenta/release de GitHub del proyecto de origen. Subir de versión implica recalcular y
// cambiar el hash aquí a mano, nunca confiar "lo que venga".
package install

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// DownloadVerified baja url a destPath con permisos perm, calculando el sha256 sobre la marcha.
// Si wantHash no es "", y no coincide, borra el archivo y devuelve error (nunca deja un binario
// a medio verificar en el sitio final).
func DownloadVerified(url, destPath, wantHash string, perm os.FileMode) error {
	if dir := filepath.Dir(destPath); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creando carpeta %s: %w", dir, err)
		}
	}
	tmp := destPath + ".download"
	defer os.Remove(tmp)

	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("descargando %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("descargando %s: HTTP %d", url, resp.StatusCode)
	}

	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(out, io.TeeReader(resp.Body, h))
	out.Close()
	if err != nil {
		return fmt.Errorf("guardando %s: %w", destPath, err)
	}

	got := hex.EncodeToString(h.Sum(nil))
	if wantHash != "" && got != wantHash {
		return fmt.Errorf("hash no coincide para %s: esperaba %s, bajó %s (descarga corrupta, espejo distinto, o la release cambió)", url, wantHash, got)
	}
	return os.Rename(tmp, destPath)
}

// WriteSystemdUnit escribe el .service y recarga systemd (no inicia el servicio: eso lo decide
// el llamador, para poder generar la config primero).
func WriteSystemdUnit(name, unit string) error {
	path := "/etc/systemd/system/" + name + ".service"
	if err := os.WriteFile(path, []byte(unit), 0o644); err != nil {
		return err
	}
	return runQuiet("systemctl", "daemon-reload")
}
