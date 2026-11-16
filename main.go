package main

import (
	"fmt"
	"os"

	"github.com/IanOliv/gh-openapi/cmd"
)

func main() {
	if err := cmd.Run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}
