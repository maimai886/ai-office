package main

import (
	"os"

	"github.com/maimai886/ai-office/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
