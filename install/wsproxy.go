package install

import (
	"encoding/json"
	"fmt"
	"os"
)

const wsProxyDefaultPort = 80

func init() {
	Register(Protocol{Name: "wsproxy", Install: installWSProxy})
}

// el mismo formato de internal/wsproxy.wsConfigFile en el binario (duplicado a propósito: este paquete
// no depende de cmd/, y no vale la pena un tercer paquete solo por un struct).
type wsFileCfg struct {
	Listen      string           `json:"listen"`
	DefaultHost string           `json:"default_host"`
	DefaultPort int              `json:"default_port"`
	Allowed     []map[string]any `json:"allowed"`
	Status      string           `json:"status"`
	Banner      string           `json:"banner"`
	ExtraHeader string           `json:"extra_header"`
}

func installWSProxy(opts Options) (Summary, error) {
	var sum Summary
	wsProxyPort := opts.Port("wsproxy", wsProxyDefaultPort)
	dir := "/etc/ltmproto/ws"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return sum, err
	}
	allowed := []map[string]any{
		{"Host": "127.0.0.1", "Port": 22}, // SSH directo
	}
	// si Xray/BHTTPX ya están instalados (o se instalan en esta misma pasada de --all), el proxy
	// debe poder llevarles tráfico por X-Real-Host, igual que hace ltmssh hoy.
	for _, p := range []int{opts.Port("xray-vless", xrayVXPort), opts.Port("xray-vmess", xrayVMPort), bhttpxPort} {
		allowed = append(allowed, map[string]any{"Host": "127.0.0.1", "Port": p})
	}
	cfg := wsFileCfg{
		Listen:      fmt.Sprintf("0.0.0.0:%d", wsProxyPort),
		DefaultHost: "127.0.0.1",
		DefaultPort: 22,
		Allowed:     allowed,
		Status:      "101 Switching Protocols",
		Banner:      "SSHFREE LTM by DarkZFull",
	}
	raw, _ := json.MarshalIndent(cfg, "", "  ")
	path := fmt.Sprintf("%s/%d.json", dir, wsProxyPort)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return sum, err
	}
	unit := fmt.Sprintf(`[Unit]
Description=LTM WS/HTTP proxy puerto %d
After=network.target

[Service]
Type=simple
User=root
ExecStart=/usr/local/bin/ltmproto wsproxy -config %s
Restart=always
RestartSec=3
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
`, wsProxyPort, path)
	if err := WriteSystemdUnit("ltm-ws", unit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-ws"); err != nil {
		return sum, err
	}
	sum.Add("WebSocket  puerto TCP %d -> local 127.0.0.1:22 (SSH). Agrega más destinos editando %s y reiniciando ltm-ws.", wsProxyPort, path)
	return sum, nil
}
