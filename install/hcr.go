package install

import "fmt"

// HCR + BHTTPX compartiendo el puerto 8080, igual que en ltmssh: ltm-hcrmux demuxa por el primer byte
// de la conexión (HCR vs BHTTP) y manda cada una a su puerto real local.
const (
	hcrServerBin = "/usr/local/lib/ltm-hcr/hcr-server"
	hcrmuxBin    = "/usr/local/bin/ltm-hcrmux"
	hcrLocalPort = 18080 // hcr-server, solo loopback
	hcrmuxPort   = 8080  // puerto público compartido (HCR + BHTTPX)
)

func init() {
	Register(Protocol{Name: "hcr", Install: installHCR})
}

func installHCR(opts Options) (Summary, error) {
	var sum Summary
	if err := EnsureAsset("hcr-server", hcrServerBin, 0o755); err != nil {
		return sum, fmt.Errorf("hcr: %w", err)
	}
	if err := EnsureAsset("ltm-hcrmux", hcrmuxBin, 0o755); err != nil {
		return sum, fmt.Errorf("hcr: %w", err)
	}

	hcrUnit := fmt.Sprintf(`[Unit]
Description=HCR server (LTM), solo loopback
After=network.target

[Service]
Type=simple
ExecStart=%s --listen 127.0.0.1:%d --target 127.0.0.1:22 --transport plain --max-download-frame 6144 --download-poll-timeout 8s --max-sessions-per-ip 32
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, hcrServerBin, hcrLocalPort)
	if err := WriteSystemdUnit("ltm-hcr", hcrUnit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-hcr"); err != nil {
		return sum, err
	}

	// el demuxer necesita que bhttpx (módulo "bhttpx") ya esté escuchando en 127.0.0.1:bhttpxPort;
	// si no está instalado todavía, igual arranca: simplemente esa pata del demux no tendrá con quién
	// hablar hasta que se instale bhttpx (el orden no importa, systemd reintenta la conexión por sesión).
	muxUnit := fmt.Sprintf(`[Unit]
Description=LTM: puerto %d compartido (HCR + BHTTPX)
After=network.target ltm-hcr.service ltm-bhttpx.service
Wants=ltm-hcr.service ltm-bhttpx.service

[Service]
Type=simple
ExecStart=%s -listen :%d -hcr 127.0.0.1:%d -bhttp 127.0.0.1:%d
Restart=always
RestartSec=2
LimitNOFILE=1048576
AmbientCapabilities=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
`, hcrmuxPort, hcrmuxBin, hcrmuxPort, hcrLocalPort, bhttpxPort)
	if err := WriteSystemdUnit("ltm-hcrmux", muxUnit); err != nil {
		return sum, err
	}
	if err := EnableStart("ltm-hcrmux"); err != nil {
		return sum, err
	}

	sum.Add("HCR + BHTTP  puerto %d (comparte HCR y BHTTPX, igual que ltmssh). Si no instalaste \"bhttpx\" en esta misma pasada, instálalo para que la parte BHTTP funcione.", hcrmuxPort)
	return sum, nil
}
