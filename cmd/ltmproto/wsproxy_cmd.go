package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"ltmproto/wsproxy"
)

// wsConfigFile es el formato del JSON que genera el instalador (uno por puerto, en /etc/ltmproto/ws/<puerto>.json).
type wsConfigFile struct {
	Listen      string           `json:"listen"`
	DefaultHost string           `json:"default_host"`
	DefaultPort int              `json:"default_port"`
	Allowed     []wsproxy.Target `json:"allowed"`
	Status      string           `json:"status"`
	Banner      string           `json:"banner"`
	ExtraHeader string           `json:"extra_header"`
}

func cmdWSProxy(args []string) {
	fs := flag.NewFlagSet("wsproxy", flag.ExitOnError)
	cfgPath := fs.String("config", "", "ruta al JSON de configuración (lo escribe 'ltmproto install')")
	_ = fs.Parse(args)
	if *cfgPath == "" {
		log.Fatal("uso: ltmproto wsproxy -config /etc/ltmproto/ws/80.json")
	}
	raw, err := os.ReadFile(*cfgPath)
	if err != nil {
		log.Fatalf("leyendo config: %v", err)
	}
	var f wsConfigFile
	if err := json.Unmarshal(raw, &f); err != nil {
		log.Fatalf("config inválida: %v", err)
	}
	cfg := wsproxy.Config{
		ListenAddr:  f.Listen,
		DefaultHost: f.DefaultHost,
		DefaultPort: f.DefaultPort,
		Allowed:     f.Allowed,
		StatusLine:  f.Status,
		Banner:      f.Banner,
		ExtraHeader: f.ExtraHeader,
	}
	if err := wsproxy.Run(cfg); err != nil {
		log.Fatal(err)
	}
}

func init() {
	registerCommand("wsproxy", "corre el proxy WS/HTTP de un puerto (lo usa el servicio systemd, no se llama a mano)", cmdWSProxy)
}

var _ = fmt.Sprintf
