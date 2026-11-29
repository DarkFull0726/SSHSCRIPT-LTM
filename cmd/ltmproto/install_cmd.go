package main

import (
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

func detectServerIP() string {
	client := &http.Client{Timeout: 5 * time.Second}
	for _, url := range []string{"https://ifconfig.me", "https://api.ipify.org"} {
		resp, err := client.Get(url)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		ip := strings.TrimSpace(string(b))
		if ip != "" {
			return ip
		}
	}
	return "127.0.0.1"
}

// portFlags acumula --port nombre=número (repetible).
type portFlags map[string]int

func (p portFlags) String() string { return fmt.Sprint(map[string]int(p)) }
func (p portFlags) Set(v string) error {
	k, n, ok := strings.Cut(v, "=")
	port, err := strconv.Atoi(n)
	if !ok || err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("usa --port nombre=número (ej. --port trojan=8446)")
	}
	p[k] = port
	return nil
}

func cmdInstall(args []string) {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	all := fs.Bool("all", false, "instala todos los protocolos registrados, sin preguntar nada")
	only := fs.String("only", "", "lista separada por comas de protocolos a instalar (en vez de --all)")
	domain := fs.String("domain", "", "dominio para TLS (opcional; sin esto se usa la IP y certificado autofirmado)")
	ports := portFlags{}
	fs.Var(ports, "port", "cambia un puerto por defecto: wsproxy | trojan | reality | xray-vless | xray-vmess (ej. --port trojan=8446)")
	_ = fs.Parse(args)

	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "ltmproto install necesita root")
		os.Exit(1)
	}
	if !*all && *only == "" {
		fmt.Fprintln(os.Stderr, "uso: ltmproto install --all   (o --only hysteria2,wsproxy)")
		os.Exit(1)
	}

	fmt.Println("Detectando IP pública...")
	ip := detectServerIP()
	opts := install.Options{ServerIP: ip, Domain: *domain, Ports: ports}
	fmt.Printf("IP: %s   Dominio: %s\n\n", ip, orNone(*domain))

	host := ip
	if *domain != "" {
		host = *domain
	}
	if err := install.SaveHost(host); err != nil {
		fmt.Fprintln(os.Stderr, "aviso: no pude guardar el host:", err)
	}
	self, _ := os.Executable()
	if err := install.InstallCore(self); err != nil {
		fmt.Fprintln(os.Stderr, "aviso: instalando el núcleo (ltmproto, alias menu, limpieza automática):", err)
	}

	var wanted map[string]bool
	if *only != "" {
		wanted = map[string]bool{}
		for _, n := range strings.Split(*only, ",") {
			wanted[strings.TrimSpace(n)] = true
		}
	}

	needAPT := false
	for _, p := range install.All() {
		if wanted != nil && !wanted[p.Name] {
			continue
		}
		if m, ok := install.MetaOf(p.Name); ok && len(m.Packages) > 0 {
			needAPT = true
		}
	}
	if needAPT {
		fmt.Println("Actualizando la lista de paquetes (apt-get update)...")
		install.AptUpdate()
	}

	var ok, failed []string
	var allLines []string
	for _, p := range install.All() {
		if wanted != nil && !wanted[p.Name] {
			continue
		}
		fmt.Printf("== %s ==\n", p.Name)
		sum, err := p.Install(opts)
		if err != nil {
			fmt.Printf("  FALLÓ: %v\n\n", err)
			failed = append(failed, p.Name)
			continue
		}
		for _, l := range sum.Lines {
			fmt.Printf("  %s\n", l)
			allLines = append(allLines, l)
		}
		fmt.Println()
		ok = append(ok, p.Name)
	}

	fmt.Println(strings.Repeat("=", 60))
	fmt.Printf("Instalados OK (%d): %s\n", len(ok), strings.Join(ok, ", "))
	if len(failed) > 0 {
		fmt.Printf("Fallaron (%d): %s   -- revisa el error de arriba de cada uno\n", len(failed), strings.Join(failed, ", "))
	}
	fmt.Println()
	fmt.Println("Credenciales / puertos:")
	for _, l := range allLines {
		fmt.Println("  " + l)
	}
}

func orNone(s string) string {
	if s == "" {
		return "(ninguno, autofirmado)"
	}
	return s
}

func init() {
	registerCommand("install", "instala protocolos de un solo (--all) o algunos (--only a,b,c)", cmdInstall)
}
