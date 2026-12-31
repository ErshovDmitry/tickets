package main

import (
	"os"
	"strings"
)

var version = "dev"

func main() {
	env := make(map[string]string, len(os.Environ()))
	for _, e := range os.Environ() {
		if i := strings.IndexByte(e, '='); i >= 0 {
			env[e[:i]] = e[i+1:]
		}
	}
	code := run(os.Args[1:], env, os.Stdout, os.Stderr)
	os.Exit(code)
}
