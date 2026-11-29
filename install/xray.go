package install

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
)

// uuidv4 genera un UUID versión 4 (aleatorio) sin depender de un paquete externo: lo único que se
// necesita aquí es un identificador único de cliente, no toda la librería uuid.
func uuidv4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

const (
	xrayBin    = "/usr/local/bin/ltm-xray"
	xrayDir    = "/etc/ltmproto/xray"
	xrayVXPort = 8883 // VLESS-XHTTP, detrás del proxy WS (igual que ltmssh)
	xrayVMPort = 8443 // VMess, detrás del proxy WS
	xrayTRPort = 443  // Trojan, directo (tiene su propio TLS, no necesita el proxy WS)
	xrayRLPort = 2083 // VLESS + REALITY, directo (no pasa por el proxy WS: necesita el TLS real)

	// REALITY imita el saludo TLS de un sitio real (no hace falta dominio propio ni certificado):
	// el que detecta desde afuera ve una conexión normal a ese sitio. www.microsoft.com es una
	// elección común en las guías de REALITY (TLS 1.3 + HTTP/2, CDN grande y estable), pero se
	// puede cambiar sin recompilar: queda en config.json, campo "dest"/"serverNames".
	xrayRealityDest       = "www.microsoft.com:443"
	xrayRealityServerName = "www.microsoft.com"
)

// Etiquetas de los inbounds (las usa también la gestión de usuarios).
const (
	TagVLESSXHTTP  = "vless-xhttp"
	TagVMess       = "vmess"
	TagVLESSReal   = "vless-reality"
	TagTrojan      = "trojan"
	xrayMetaFile   = xrayDir + "/meta.json"
	xrayConfigFile = xrayDir + "/config.json"
)

func init() {
	Register(Protocol{Name: "xray", Install: installXray})
}

type xInbound struct {
	Tag            string         `json:"tag"`
	Listen         string         `json:"listen"`
	Port           int            `json:"port"`
	Protocol       string         `json:"protocol"`
	Settings       map[string]any `json:"settings"`
	StreamSettings map[string]any `json:"streamSettings,omitempty"`
}

type xConfig struct {
	Log       map[string]string `json:"log"`
	Inbounds  []xInbound        `json:"inbounds"`
	Outbounds []map[string]any  `json:"outbounds"`
}

// XrayMeta es lo que hace falta para armar enlaces de cliente (la llave privada NO se guarda aquí).
type XrayMeta struct {
	Host       string `json:"host"`
	TrojanPort int    `json:"trojan_port"`
	RealityPort int   `json:"reality_port"`
	VLESSPort  int    `json:"vless_port"`
	VMessPort  int    `json:"vmess_port"`
	RealityPK string `json:"reality_public_key"`
	ShortID   string `json:"short_id"`
	SNI       string `json:"sni"`
	Dest      string `json:"dest"`
}

// LoadXrayMeta lee los metadatos guardados al instalar.
func LoadXrayMeta() (XrayMeta, error) {
	var m XrayMeta
	raw, err := os.ReadFile(xrayMetaFile)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(raw, &m)
}

func installXray(opts Options) (Summary, error) {
	var sum Summary
	if err := os.MkdirAll(xrayDir, 0o755); err != nil {
		return sum, err
	}
	if err := EnsureAsset("xray", xrayBin, 0o755); err != nil {
		return sum, fmt.Errorf("xray: %w", err)
	}

	host := opts.Domain
	if host == "" {
		host = opts.ServerIP
	}
	pVX, pVM := opts.Port("xray-vless", xrayVXPort), opts.Port("xray-vmess", xrayVMPort)
	pRL, pTR := opts.Port("reality", xrayRLPort), opts.Port("trojan", xrayTRPort)

	// Idempotente: si ya hay configuración, NO se regenera (cambiaría las llaves REALITY y los UUID
	// de todos los clientes existentes). Solo se asegura que el servicio esté arriba.
	if _, err := os.Stat(xrayConfigFile); err == nil {
		if err := EnableStart("ltm-xray"); err != nil {
			return sum, err
		}
		sum.Add("Xray ya estaba instalado: se conserva la configuración y los clientes. Usa 'ltmproto user add --proto xray-reality' para crear más.")
		return sum, nil
	}

	uid1, uid2, uid3 := uuidv4(), uuidv4(), uuidv4()
	trojanPass := randomHex(12)

	realityPriv, realityPub, err := realityKeyPair()
	if err != nil {
		return sum, fmt.Errorf("xray: llaves REALITY: %w", err)
	}
	sid := shortID()

	certPath := xrayDir + "/trojan.crt"
	keyPath := xrayDir + "/trojan.key"
	if _, err := os.Stat(certPath); err != nil {
		if err := genSelfSignedCert(certPath, keyPath, host); err != nil {
			return sum, fmt.Errorf("xray trojan cert: %w", err)
		}
	}

	cfg := xConfig{
		Log: map[string]string{"loglevel": "warning"},
		Inbounds: []xInbound{
			{
				Tag: TagVLESSXHTTP, Listen: "127.0.0.1", Port: pVX, Protocol: "vless",
				Settings: map[string]any{
					"clients":    []map[string]any{{"id": uid1, "email": "ltmproto-vless", "level": 0}},
					"decryption": "none",
				},
				StreamSettings: map[string]any{
					"network": "xhttp", "security": "none",
					"xhttpSettings": map[string]any{"path": "/", "mode": "auto"},
				},
			},
			{
				Tag: TagVMess, Listen: "127.0.0.1", Port: pVM, Protocol: "vmess",
				Settings: map[string]any{
					"clients": []map[string]any{{"id": uid2, "alterId": 0, "email": "ltmproto-vmess"}},
				},
			},
			{
				Tag: TagVLESSReal, Listen: "0.0.0.0", Port: pRL, Protocol: "vless",
				Settings: map[string]any{
					"clients":    []map[string]any{{"id": uid3, "flow": "xtls-rprx-vision", "email": "ltmproto-reality", "level": 0}},
					"decryption": "none",
				},
				StreamSettings: map[string]any{
					"network": "tcp", "security": "reality",
					"realitySettings": map[string]any{
						"dest":        xrayRealityDest,
						"serverNames": []string{xrayRealityServerName},
						"privateKey":  realityPriv,
						"shortIds":    []string{sid},
					},
				},
			},
			{
				Tag: TagTrojan, Listen: "0.0.0.0", Port: pTR, Protocol: "trojan",
				Settings: map[string]any{
					"clients":   []map[string]any{{"password": trojanPass, "email": "ltmproto-trojan", "level": 0}},
					"fallbacks": []map[string]any{{"dest": "127.0.0.1:22"}}, // lo que no es Trojan sigue a SSH, nada se rompe
				},
				StreamSettings: map[string]any{
					"network": "tcp", "security": "tls",
					"tlsSettings": map[string]any{
						"certificates": []map[string]any{{"certificateFile": certPath, "keyFile": keyPath}},
					},
				},
			},
		},
		Outbounds: []map[string]any{{"protocol": "freedom"}},
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(xrayConfigFile, raw, 0o600); err != nil {
		return sum, err
	}
	meta, _ := json.MarshalIndent(XrayMeta{Host: host, TrojanPort: pTR, RealityPort: pRL, VLESSPort: pVX, VMessPort: pVM, RealityPK: realityPub, ShortID: sid, SNI: xrayRealityServerName, Dest: xrayRealityDest}, "", "  ")
	if err := os.WriteFile(xrayMetaFile, meta, 0o600); err != nil {
		return sum, err
	}

	if out, err := exec.Command(xrayBin, "run", "-test", "-c", xrayConfigFile).CombinedOutput(); err != nil {
		_ = os.Remove(xrayConfigFile) // no dejar una config inválida: la próxima corrida la regenera
		return sum, fmt.Errorf("config de xray inválida: %v: %s", err, string(out))
	}

	unit := fmt.Sprintf(`[Unit]
Description=LTM Xray (VLESS-XHTTP + VMess + REALITY + Trojan)
After=network.target

[Service]
Type=simple
ExecStart=%s run -c %s
Restart=always
RestartSec=3
NoNewPrivileges=true
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
`, xrayBin, xrayConfigFile)
	if err := WriteSystemdUnit("ltm-xray", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-xray"); err != nil {
		return sum, err
	}

	sum.Add("Xray VLESS-XHTTP  127.0.0.1:%d (entra por el proxy WS puerto 80, X-Real-Host: 127.0.0.1:%d)  uuid %s", pVX, pVX, uid1)
	sum.Add("Xray VMess        127.0.0.1:%d (entra por el proxy WS puerto 80, X-Real-Host: 127.0.0.1:%d)  uuid %s", pVM, pVM, uid2)
	sum.Add("Xray VLESS+REALITY  %s:%d  uuid %s  flow xtls-rprx-vision  publicKey %s  shortId %s  serverName %s  (el más difícil de detectar/bloquear: imita TLS real a %s, sin certificado propio)", host, pRL, uid3, realityPub, sid, xrayRealityServerName, xrayRealityDest)
	sum.Add("Xray Trojan       %s:%d  password %s  (TLS autofirmado: \"insecure\" en el cliente si no usaste dominio; lo que no es Trojan cae a SSH, no rompe nada)", host, pTR, trojanPass)
	return sum, nil
}
