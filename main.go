package main

import (
	"fmt"
	"os"

	"github.com/cedar10bits/zazat/internal/cli"
)

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "zazat: %v\n", err)
		os.Exit(2)
	}
	os.Exit(cli.Run(os.Args[1:], cwd, os.Stdout, os.Stderr))
}
