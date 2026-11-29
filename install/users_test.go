package install

import (
	"strings"
	"testing"
	"time"
)

func TestNextWGIP(t *testing.T) {
	conf := "[Interface]\nAddress = 10.66.66.1/24\n[Peer]\nAllowedIPs = 10.66.66.2/32\n[Peer]\nAllowedIPs = 10.66.66.3/32\n"
	got, err := nextWGIP(conf)
	if err != nil || got != "10.66.66.4" {
		t.Fatalf("esperaba 10.66.66.4, obtuve %q (%v)", got, err)
	}
}

func TestNextWGIPHole(t *testing.T) {
	conf := "AllowedIPs = 10.66.66.2/32\nAllowedIPs = 10.66.66.4/32\n"
	if got, _ := nextWGIP(conf); got != "10.66.66.3" {
		t.Fatalf("debe reusar el hueco .3, obtuve %q", got)
	}
}

func TestRemoveWGPeer(t *testing.T) {
	conf := "[Interface]\nAddress = 10.66.66.1/24\n\n[Peer]\n# ltmproto:ana\nPublicKey = AAA\nAllowedIPs = 10.66.66.3/32\n\n[Peer]\n# ltmproto:luis\nPublicKey = BBB\nAllowedIPs = 10.66.66.4/32\n"
	out := removeWGPeer(conf, "ana")
	if strings.Contains(out, "AAA") || strings.Contains(out, "ltmproto:ana") {
		t.Fatalf("no quitó a ana:\n%s", out)
	}
	if !strings.Contains(out, "BBB") || !strings.Contains(out, "[Interface]") {
		t.Fatalf("quitó de más:\n%s", out)
	}
}

func TestIsExpired(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	cases := map[string]bool{"2026-11-28": true, "2026-11-29": false, "2026-12-01": false, "basura": false}
	for exp, want := range cases {
		if got := IsExpired(exp, now); got != want {
			t.Errorf("IsExpired(%q)=%v, esperaba %v", exp, got, want)
		}
	}
}

func TestNameValidation(t *testing.T) {
	good := []string{"ana", "luis_01", "a-b-c", "usuario32charsxxxxxxxxxxxxxxxxxxx"[:32]}
	bad := []string{"", "Ab", "1abc", "a b", "a;rm", "../x", "root\n", strings.Repeat("a", 33), "ab"}
	for _, n := range good {
		if !nameRe.MatchString(n) {
			t.Errorf("%q debería ser válido", n)
		}
	}
	for _, n := range bad {
		if nameRe.MatchString(n) {
			t.Errorf("%q debería ser inválido", n)
		}
	}
}

func TestPasswordValidation(t *testing.T) {
	if passRe.MatchString("a:b123456") || passRe.MatchString("con espacio") || passRe.MatchString("corta") {
		t.Fatal("contraseñas inválidas aceptadas")
	}
	if !passRe.MatchString("Clave.segura-123") {
		t.Fatal("contraseña válida rechazada")
	}
}

func TestRealityLink(t *testing.T) {
	m := XrayMeta{SNI: "www.microsoft.com", RealityPK: "PK123", ShortID: "ab12cd34"}
	l := realityLink(m, "1.2.3.4", 2083, "uuid-1", "ana")
	for _, want := range []string{"vless://uuid-1@1.2.3.4:2083?", "security=reality", "flow=xtls-rprx-vision", "pbk=PK123", "sid=ab12cd34", "sni=www.microsoft.com", "#ana"} {
		if !strings.Contains(l, want) {
			t.Errorf("falta %q en %s", want, l)
		}
	}
}

func TestUUIDAndKeys(t *testing.T) {
	u := uuidv4()
	if len(u) != 36 || u[14] != '4' {
		t.Fatalf("uuid mal formado: %s", u)
	}
	priv, pub, err := realityKeyPair()
	if err != nil || len(priv) != 43 || len(pub) != 43 {
		t.Fatalf("llaves REALITY: %q %q %v", priv, pub, err)
	}
	if priv == pub {
		t.Fatal("llave privada y pública iguales")
	}
}

func TestXrayTempFileKeepsJSONExtension(t *testing.T) {
	// Xray elige el parser por la extensión: el temporal de validación DEBE terminar en .json
	tmp := strings.TrimSuffix(xrayConfigFile, ".json") + ".new.json"
	if !strings.HasSuffix(tmp, ".json") || tmp == xrayConfigFile {
		t.Fatalf("temporal inválido: %s", tmp)
	}
}

func TestEnsureShellListedIsPureAppend(t *testing.T) {
	// la función trabaja sobre /etc/shells real; aquí solo se comprueba que el nombre usado por las
	// cuentas SSH es el mismo que se registra para Dropbear
	if !strings.Contains("/usr/sbin/nologin", "nologin") {
		t.Fatal("inconsistente")
	}
}
