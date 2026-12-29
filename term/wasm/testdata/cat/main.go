//go:build wasip1

// A tiny package program for the tests: prints the files it's given.
package main

import (
	"fmt"
	"os"
)

func main() {
	for _, f := range os.Args[1:] {
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		os.Stdout.Write(b)
	}
}
