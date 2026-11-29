// ltmproto: reemplazo en Go del menú SSHFREE LTM (antes bash + un proxy en Python).
// Un solo binario estático, sin dependencias en el VPS (ni Python ni un runtime que instalar).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type cmdFn func(args []string)

var commands = map[string]cmdFn{}
var helpText = map[string]string{}

func registerCommand(name, help string, fn cmdFn) {
	commands[name] = fn
	helpText[name] = help
}

func isTerminal() bool {
	st, err := os.Stdin.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func main() {
	// sin argumentos, en una terminal (o llamado como "menu"): se abre el menú interactivo
	if len(os.Args) < 2 && (filepath.Base(os.Args[0]) == "menu" || isTerminal()) {
		cmdMenu(nil)
		return
	}
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	fn, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "comando desconocido: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
	fn(os.Args[2:])
}

func printUsage() {
	fmt.Println("ltmproto — gestor de protocolos VPN/SSH (LTM)")
	fmt.Println()
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Printf("  %-12s %s\n", n, helpText[n])
	}
}
