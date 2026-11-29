package install

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
)

func fileMode(p uint32) os.FileMode { return os.FileMode(p) }

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// EnsureAsset deja destPath listo con el binario ya probado en ltmssh, verificado por hash.
// Si ya existe con el hash correcto, no vuelve a descargar (instalar dos veces no duplica tráfico).
func EnsureAsset(name, destPath string, perm uint32) error {
	if got, err := sha256File(destPath); err == nil && got == assetHash[name] {
		return nil
	}
	return fetchAsset(name, destPath, perm)
}
