package main

import (
	"fmt"
	"os"

	"github.com/0xHackerSpace/gh-openapi/cmd"
)

func main() {
	if err := cmd.Run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
