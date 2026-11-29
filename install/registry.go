package install

import "fmt"

// Protocol es lo mínimo que necesita el orquestador para instalar algo "de un solo".
// Install debe ser idempotente: correrlo dos veces no debe romper nada ni duplicar reglas.
type Protocol struct {
	Name    string
	Install func(opts Options) (Summary, error)
}

// Options son los valores que el autoscript decide solo (puertos por defecto, dominio si hace falta),
// para que `install --all` no pregunte nada interactivo.
type Options struct {
	ServerIP string
	Domain   string         // vacío si no hay dominio (varios protocolos piden uno para TLS)
	Ports    map[string]int // sobrescribe puertos por defecto: wsproxy, trojan, reality, xray-vless, xray-vmess
}

// Port devuelve el puerto configurado para key, o def si no se pidió otro.
func (o Options) Port(key string, def int) int {
	if p, ok := o.Ports[key]; ok && p > 0 && p < 65536 {
		return p
	}
	return def
}

// Summary es lo que se le imprime al operador al final de `install --all` (puerto, usuario, clave...).
type Summary struct {
	Lines []string
}

var registry []Protocol

func Register(p Protocol) { registry = append(registry, p) }

func All() []Protocol { return registry }

func (s *Summary) Add(format string, a ...any) {
	s.Lines = append(s.Lines, fmt.Sprintf(format, a...))
}
