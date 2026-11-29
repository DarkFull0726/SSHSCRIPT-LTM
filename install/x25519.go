package install

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
)

// realityKeyPair genera un par de llaves X25519 para REALITY, en el mismo formato que usa
// `xray x25519` (base64.RawURLEncoding sobre los 32 bytes crudos) pero sin ejecutar ese binario:
// Go trae X25519 en su librería estándar (crypto/ecdh) desde la 1.20.
func realityKeyPair() (priv, pub string, err error) {
	curve := ecdh.X25519()
	key, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	enc := base64.RawURLEncoding
	return enc.EncodeToString(key.Bytes()), enc.EncodeToString(key.PublicKey().Bytes()), nil
}

// shortID genera un shortId de REALITY: hexadecimal, longitud par, hasta 16 caracteres.
func shortID() string { return randomHex(4) }
