package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"ltmproto/install"
)

var stdin = bufio.NewReader(os.Stdin)

func ask(prompt, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", prompt, def)
	} else {
		fmt.Printf("%s: ", prompt)
	}
	line, _ := stdin.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func pause() {
	fmt.Print("\nENTER para volver al menú...")
	_, _ = stdin.ReadString('\n')
}

// guarded corre una acción del menú: si un subcomando llama a fatalf, en vez de cerrar el programa
// entero se muestra el error y se vuelve al menú.
func guarded(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			if m, ok := r.(menuError); ok {
				fmt.Println("\nERROR:", string(m))
				pause()
				return
			}
			panic(r)
		}
	}()
	fn()
}

type menuError string

var inMenu bool

func cmdMenu(args []string) {
	if os.Geteuid() != 0 {
		fatalf("el menú necesita root (usa sudo)")
	}
	inMenu = true
	for {
		fmt.Print("\033[2J\033[H")
		fmt.Printf("== LTM · gestor de protocolos (ltmproto %s) ==\n\n", install.Version)
		fmt.Println("  1) Instalar TODOS los protocolos")
		fmt.Println("  2) Instalar uno o varios")
		fmt.Println("  3) Estado de los protocolos")
		fmt.Println("  4) Crear cuenta")
		fmt.Println("  5) Listar cuentas")
		fmt.Println("  6) Borrar cuenta")
		fmt.Println("  7) Renovar cuenta")
		fmt.Println("  8) Borrar cuentas vencidas ahora")
		fmt.Println("  9) Actualizar ltmproto")
		fmt.Println("  0) Salir")
		fmt.Println()
		choice := ask("Opción", "")
		guarded(func() { menuAction(choice) })
		if choice == "0" || choice == "q" {
			return
		}
	}
}

func menuAction(choice string) {
	{
		switch choice {
		case "1":
			cmdInstall([]string{"--all"})
			pause()
		case "2":
			var names []string
			for _, p := range install.All() {
				names = append(names, p.Name)
			}
			fmt.Println("Disponibles:", strings.Join(names, ", "))
			sel := ask("Cuáles (separados por coma)", "")
			if sel != "" {
				cmdInstall([]string{"--only", strings.ReplaceAll(sel, " ", "")})
			}
			pause()
		case "3":
			cmdStatus(nil)
			pause()
		case "4":
			fmt.Println("Tipos:", strings.Join(install.Protos, ", "))
			proto := ask("Tipo", "ssh")
			name := ask("Nombre", "")
			days, _ := strconv.Atoi(ask("Días de validez", "30"))
			pass := ""
			if proto == "ssh" || proto == "zivpn" || proto == "xray-trojan" {
				pass = ask("Contraseña (vacío = generar)", "")
			}
			u, lines, err := install.AddUser(proto, name, days, pass)
			if err != nil {
				fmt.Println("\nERROR:", err)
			} else {
				fmt.Printf("\nCuenta creada: %s (%s), vence el %s\n", u.Name, u.Proto, u.Expires)
				printLines(lines)
			}
			pause()
		case "5":
			us, err := install.ListUsers()
			if err != nil {
				fmt.Println("ERROR:", err)
			} else if len(us) == 0 {
				fmt.Println("No hay cuentas.")
			} else {
				fmt.Printf("%-24s %-14s %-12s %s\n", "NOMBRE", "PROTOCOLO", "VENCE", "ESTADO")
				for _, u := range us {
					st := "ok"
					if install.IsExpired(u.Expires, time.Now()) {
						st = "VENCIDA"
					}
					fmt.Printf("%-24s %-14s %-12s %s\n", u.Name, u.Proto, u.Expires, st)
				}
			}
			pause()
		case "6":
			name := ask("Nombre de la cuenta a borrar", "")
			if ask("¿Seguro? (si/no)", "no") == "si" {
				if err := install.DeleteUser(name); err != nil {
					fmt.Println("ERROR:", err)
				} else {
					fmt.Println("Borrada.")
				}
			}
			pause()
		case "7":
			name := ask("Nombre de la cuenta", "")
			days, _ := strconv.Atoi(ask("Días a sumar", "30"))
			if exp, err := install.RenewUser(name, days); err != nil {
				fmt.Println("ERROR:", err)
			} else {
				fmt.Println("Vence el", exp)
			}
			pause()
		case "8":
			removed, err := install.CleanupExpired()
			fmt.Printf("Borradas: %d %v\n", len(removed), removed)
			if err != nil {
				fmt.Println("ERROR:", err)
			}
			pause()
		case "9":
			cmdUpdate(nil)
			pause()
		}
	}
}

func init() {
	registerCommand("menu", "menú interactivo (también se abre al escribir: menu)", cmdMenu)
}
