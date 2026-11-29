package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"ltmproto/install"
)

func printLines(lines []string) {
	for _, l := range lines {
		for _, sub := range strings.Split(l, "\n") { // algunas líneas (config de WireGuard) traen saltos internos
			fmt.Println("  " + sub)
		}
	}
}

func cmdUser(args []string) {
	if len(args) == 0 {
		userUsage()
		os.Exit(1)
	}
	if os.Geteuid() != 0 {
		fatalf("la gestión de cuentas necesita root")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "add":
		fs := flag.NewFlagSet("user add", flag.ExitOnError)
		proto := fs.String("proto", "ssh", "tipo: "+strings.Join(install.Protos, " | "))
		days := fs.Int("days", 30, "días de validez")
		pass := fs.String("password", "", "contraseña (vacío = se genera una)")
		_ = fs.Parse(rest)
		if fs.NArg() != 1 {
			fatalf("uso: ltmproto user add [--proto ssh] [--days 30] [--password X] NOMBRE")
		}
		u, lines, err := install.AddUser(*proto, fs.Arg(0), *days, *pass)
		if err != nil {
			fatalf("%v", err)
		}
		fmt.Printf("Cuenta creada: %s (%s), vence el %s\n", u.Name, u.Proto, u.Expires)
		if *pass == "" && u.Proto == "ssh" {
			fmt.Println("  (la contraseña generada se muestra una sola vez, en las líneas de conexión de abajo)")
		}
		printLines(lines)
	case "list":
		us, err := install.ListUsers()
		if err != nil {
			fatalf("%v", err)
		}
		if len(us) == 0 {
			fmt.Println("No hay cuentas.")
			return
		}
		fmt.Printf("%-24s %-14s %-12s %s\n", "NOMBRE", "PROTOCOLO", "VENCE", "ESTADO")
		for _, u := range us {
			st := "ok"
			if install.IsExpired(u.Expires, time.Now()) {
				st = "VENCIDA"
			}
			fmt.Printf("%-24s %-14s %-12s %s\n", u.Name, u.Proto, u.Expires, st)
		}
	case "del":
		if len(rest) != 1 {
			fatalf("uso: ltmproto user del NOMBRE")
		}
		if err := install.DeleteUser(rest[0]); err != nil {
			fatalf("%v", err)
		}
		fmt.Println("Cuenta borrada:", rest[0])
	case "renew":
		fs := flag.NewFlagSet("user renew", flag.ExitOnError)
		days := fs.Int("days", 30, "días a sumar")
		_ = fs.Parse(rest)
		if fs.NArg() != 1 {
			fatalf("uso: ltmproto user renew [--days 30] NOMBRE")
		}
		exp, err := install.RenewUser(fs.Arg(0), *days)
		if err != nil {
			fatalf("%v", err)
		}
		fmt.Printf("Renovada: %s vence el %s\n", fs.Arg(0), exp)
	case "cleanup":
		removed, err := install.CleanupExpired()
		if len(removed) > 0 {
			fmt.Printf("Borradas por vencimiento (%d): %s\n", len(removed), strings.Join(removed, ", "))
		}
		if err != nil {
			fatalf("%v", err)
		}
	default:
		userUsage()
		os.Exit(1)
	}
}

func userUsage() {
	fmt.Println(`uso: ltmproto user <add|list|del|renew|cleanup> ...
  add [--proto ssh] [--days 30] [--password X] NOMBRE   crea una cuenta y muestra cómo conectar
  list                                                  lista cuentas y vencimientos
  del NOMBRE                                            borra una cuenta
  renew [--days 30] NOMBRE                              suma días
  cleanup                                               borra las vencidas (corre solo cada hora)
protocolos: ` + strings.Join(install.Protos, ", "))
}

func init() {
	registerCommand("user", "cuentas: add / list / del / renew / cleanup", cmdUser)
}
