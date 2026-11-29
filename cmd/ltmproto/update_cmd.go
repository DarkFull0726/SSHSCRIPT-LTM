package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"ltmproto/install"
)

// Llave PÚBLICA con la que se verifican las actualizaciones. La privada vive solo en la máquina de
// quien publica y NUNCA en este repositorio: así, aunque alguien tome el hosting o la cuenta de
// GitHub, no puede hacer pasar un binario malicioso por una actualización legítima.
const releasePublicKeyHex = "8c8bc9fd0973856ce065d886d085e46a90e6888d039b1e5521d693f69ba0ce8a"

const updateBase = "https://ltmia.darkzfull.cloud/proto/ltmproto/"

type latestInfo struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Sig     string `json:"sig"` // base64 de la firma ed25519 del mensaje releaseMessage(version, sha256)
	File    string `json:"file"`
}

// releaseMessage es lo que se firma: incluir la versión impide que alguien sirva un binario viejo
// (con firma válida) haciéndolo pasar por el último (ataque de degradación).
func releaseMessage(version, sha string) []byte {
	return []byte("ltmproto-release-v1\n" + version + "\n" + sha)
}

// newerVersion: true si a > b comparando números separados por puntos.
func newerVersion(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func verifyRelease(info latestInfo, binary []byte) error {
	pub, err := hex.DecodeString(releasePublicKeyHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("llave pública de releases inválida en el binario")
	}
	sum := sha256.Sum256(binary)
	got := hex.EncodeToString(sum[:])
	if got != info.SHA256 {
		return fmt.Errorf("el hash del binario descargado (%s) no coincide con el anunciado (%s)", got, info.SHA256)
	}
	sig, err := base64.StdEncoding.DecodeString(info.Sig)
	if err != nil {
		return fmt.Errorf("firma ilegible: %w", err)
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), releaseMessage(info.Version, info.SHA256), sig) {
		return fmt.Errorf("FIRMA NO VÁLIDA: no se actualiza (podría ser un binario falso)")
	}
	return nil
}

func httpGet(url string, max int64) ([]byte, error) {
	c := &http.Client{Timeout: 3 * time.Minute}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, max))
}

func cmdUpdate(args []string) {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	check := fs.Bool("check", false, "solo avisa si hay versión nueva, no instala")
	_ = fs.Parse(args)

	raw, err := httpGet(updateBase+"latest.json", 1<<20)
	if err != nil {
		fatalf("no pude consultar la última versión: %v", err)
	}
	var info latestInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		fatalf("latest.json ilegible: %v", err)
	}
	if !newerVersion(info.Version, install.Version) {
		fmt.Printf("Ya tienes la última versión (%s).\n", install.Version)
		return
	}
	fmt.Printf("Hay una versión nueva: %s (tienes %s).\n", info.Version, install.Version)
	if *check {
		return
	}
	if os.Geteuid() != 0 {
		fatalf("actualizar necesita root")
	}
	if strings.ContainsAny(info.File, "/\\") || info.File == "" {
		fatalf("nombre de archivo inválido en latest.json")
	}
	bin, err := httpGet(updateBase+info.File, 128<<20)
	if err != nil {
		fatalf("descargando: %v", err)
	}
	if err := verifyRelease(info, bin); err != nil {
		fatalf("%v", err)
	}
	tmp := install.CoreBin + ".update"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		fatalf("escribiendo: %v", err)
	}
	if err := os.Rename(tmp, install.CoreBin); err != nil {
		fatalf("reemplazando el binario: %v", err)
	}
	fmt.Printf("Actualizado a %s (hash y firma verificados).\n", info.Version)
}

func init() {
	registerCommand("update", "actualiza ltmproto (descarga y verifica la firma antes de reemplazar)", cmdUpdate)
	registerCommand("version", "muestra la versión", func([]string) { fmt.Println("ltmproto", install.Version) })
}

func fatalf(f string, a ...any) {
	if inMenu {
		panic(menuError(fmt.Sprintf(f, a...))) // el menú lo atrapa y vuelve a mostrarse
	}
	fmt.Fprintf(os.Stderr, "error: "+f+"\n", a...)
	os.Exit(1)
}
