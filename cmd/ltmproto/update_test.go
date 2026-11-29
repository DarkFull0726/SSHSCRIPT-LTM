package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct{ a, b string; want bool }{
		{"0.2.0", "0.1.9", true}, {"0.10.0", "0.9.0", true}, {"1.0", "1.0.0", false},
		{"0.2.0", "0.2.0", false}, {"0.1.0", "0.2.0", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%s,%s)=%v", c.a, c.b, got)
		}
	}
}

// la firma debe cubrir versión+hash: un binario válido NO sirve para otra versión (degradación)
func TestReleaseMessageBindsVersion(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	bin := []byte("binario de prueba")
	sum := sha256.Sum256(bin)
	sha := hex.EncodeToString(sum[:])
	sig := ed25519.Sign(priv, releaseMessage("0.3.0", sha))
	if !ed25519.Verify(pub, releaseMessage("0.3.0", sha), sig) {
		t.Fatal("firma legítima rechazada")
	}
	if ed25519.Verify(pub, releaseMessage("0.2.0", sha), sig) {
		t.Fatal("la firma de 0.3.0 se aceptó para 0.2.0 (permitiría degradar)")
	}
	_ = base64.StdEncoding
}
