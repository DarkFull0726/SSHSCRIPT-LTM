// Paquete wsproxy: el "proxy WebSocket" que los clientes de HTTP Custom / HTTP Injector usan para
// entrar por el puerto 80/443 y llegar al servicio real (SSH, Dropbear, V2Ray...) en localhost.
//
// Bug que corrige (el mismo que tenía el proxy Python original y el que arreglamos en ltm-wsproxy de
// Servidor 4): el proxy original validaba el destino con `startswith("127.0.0.1")`, así que un cliente
// podía mandar `X-Real-Host: 127.0.0.1.atacante.com:443` y el proxy lo dejaba pasar igual, porque la
// cadena SÍ empieza por "127.0.0.1" aunque el host real sea otro. Resultado: cualquiera que hable el
// protocolo podía usar el servidor como proxy abierto hacia internet.
//
// Aquí el destino se resuelve con net.SplitHostPort + un parseo estricto de la IP, y se compara contra
// una lista fija de destinos permitidos (los puertos locales que el propio operador declaró al instalar
// cada protocolo). Nada que no esté en esa lista pasa, sin importar cómo esté escrito el host.
package wsproxy

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"time"
)

// Target es un destino local permitido (p. ej. 127.0.0.1:22 para SSH, 127.0.0.1:1080 para V2Ray).
type Target struct {
	Host string // siempre una IP, nunca un nombre: "127.0.0.1" o "::1"
	Port int
}

// Config de una instancia del proxy (un puerto de escucha = un proceso).
type Config struct {
	ListenAddr   string   // "0.0.0.0:80"
	DefaultHost  string   // a dónde mandar si el cliente no manda X-Real-Host (normalmente 127.0.0.1)
	DefaultPort  int      // puerto por defecto (normalmente 22, el SSH local)
	Allowed      []Target // lista blanca de destinos; vacía = solo el default
	StatusLine   string   // "101 Switching Protocols" o "200 OK" según lo que pida el cliente
	Banner       string   // texto que va en la respuesta HTTP (lo que el usuario ve como "mensaje" del server)
	ExtraHeader  string   // cabecera extra cruda (compatibilidad con configs viejas de HTTP Injector)
	BufSize      int
	IdleTimeout  time.Duration
}

func (c Config) allowedSet() map[string]bool {
	m := map[string]bool{fmt.Sprintf("%s:%d", normalizeIP(c.DefaultHost), c.DefaultPort): true}
	for _, t := range c.Allowed {
		m[fmt.Sprintf("%s:%d", normalizeIP(t.Host), t.Port)] = true
	}
	return m
}

func normalizeIP(h string) string {
	ip := net.ParseIP(h)
	if ip == nil {
		return "" // no es una IP: nunca se deja pasar (antes el bug era aceptar hosts con nombre)
	}
	return ip.String()
}

// Run arranca el proxy y bloquea. Cada conexión se atiende en su propia goroutine.
func Run(cfg Config) error {
	if cfg.BufSize == 0 {
		cfg.BufSize = 16 * 1024
	}
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = 180 * time.Second
	}
	allowed := cfg.allowedSet()
	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("escuchando en %s: %w", cfg.ListenAddr, err)
	}
	log.Printf("ltmproto wsproxy: escuchando en %s (default %s:%d, %d destinos permitidos)",
		cfg.ListenAddr, cfg.DefaultHost, cfg.DefaultPort, len(allowed))
	for {
		c, err := ln.Accept()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return err
		}
		go handleConn(c, cfg, allowed)
	}
}

func handleConn(c net.Conn, cfg Config, allowed map[string]bool) {
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReaderSize(c, cfg.BufSize)
	head, err := r.Peek(r.Buffered())
	if err != nil && len(head) == 0 {
		head, _ = readSome(r)
	}
	full, hostHeader := readHeaders(r, head)
	_ = full

	host, port, ok := resolveTarget(hostHeader, cfg.DefaultHost, cfg.DefaultPort)
	if !ok {
		writeAndClose(c, "400 Bad Request", "Host invalido")
		return
	}
	key := fmt.Sprintf("%s:%d", host, port)
	if !allowed[key] {
		// Este es el caso que antes dejaba pasar `127.0.0.1.loquesea.com`: ahora se rechaza siempre
		// que el destino exacto no esté en la lista que el operador declaró.
		writeAndClose(c, "403 Forbidden", "Destino no permitido")
		return
	}

	target, err := net.DialTimeout("tcp", key, 5*time.Second)
	if err != nil {
		writeAndClose(c, "502 Bad Gateway", "No se pudo conectar al servicio local")
		return
	}
	defer target.Close()

	status := cfg.StatusLine
	if status == "" {
		status = "200 Connection Established"
	}
	resp := "HTTP/1.1 " + status + "\r\n"
	if cfg.Banner != "" {
		resp += cfg.Banner + "\r\n"
	}
	resp += cfg.ExtraHeader
	if !strings.HasSuffix(resp, "\r\n\r\n") {
		resp += "\r\n"
	}
	_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte(resp)); err != nil {
		return
	}
	_ = c.SetDeadline(time.Time{})
	_ = target.SetDeadline(time.Time{})

	pipe(c, target, cfg.IdleTimeout)
}

func readSome(r *bufio.Reader) ([]byte, error) {
	buf := make([]byte, 4096)
	n, err := r.Read(buf)
	return buf[:n], err
}

// readHeaders lee hasta la línea en blanco que cierra las cabeceras HTTP (o hasta un tope), y devuelve
// el valor de X-Real-Host si vino. No reenvía nada todavía: solo decide a dónde conectar.
func readHeaders(r *bufio.Reader, already []byte) ([]byte, string) {
	buf := bytes.NewBuffer(already)
	deadline := time.Now().Add(3 * time.Second)
	for buf.Len() < 64*1024 && time.Now().Before(deadline) {
		if bytes.Contains(buf.Bytes(), []byte("\r\n\r\n")) {
			break
		}
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			buf.Write(line)
		}
		if err != nil {
			break
		}
	}
	raw := buf.String()
	host := ""
	for _, line := range strings.Split(raw, "\r\n") {
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "x-real-host:") {
			host = strings.TrimSpace(line[len("x-real-host:"):])
			break
		}
	}
	return buf.Bytes(), host
}

// resolveTarget interpreta el valor de X-Real-Host (o el default si viene vacío) y exige que sea una
// IP literal con puerto; nombres de dominio o formatos raros se rechazan de una vez.
func resolveTarget(hostHeader, defHost string, defPort int) (string, int, bool) {
	if hostHeader == "" {
		ip := normalizeIP(defHost)
		if ip == "" {
			return "", 0, false
		}
		return ip, defPort, true
	}
	h, p, err := net.SplitHostPort(hostHeader)
	if err != nil {
		// sin puerto explícito: se usa el puerto por defecto, pero el host SIGUE validándose como IP
		h = hostHeader
		p = strconv.Itoa(defPort)
	}
	ip := normalizeIP(h)
	if ip == "" {
		return "", 0, false
	}
	port, err := strconv.Atoi(p)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, false
	}
	return ip, port, true
}

func writeAndClose(c net.Conn, status, msg string) {
	_ = c.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_, _ = c.Write([]byte("HTTP/1.1 " + status + "\r\nContent-Length: 0\r\n\r\n" + msg))
}

func pipe(a, b net.Conn, idle time.Duration) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		buf := make([]byte, 32*1024)
		for {
			if idle > 0 {
				_ = src.SetReadDeadline(time.Now().Add(idle))
			}
			n, err := src.Read(buf)
			if n > 0 {
				if _, werr := dst.Write(buf[:n]); werr != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	_ = a.Close()
	_ = b.Close()
	<-done
	_ = io.EOF // silencia el linter sobre io sin otro uso directo
}
