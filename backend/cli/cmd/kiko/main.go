package main

import (
	"os"

	"github.com/unrealm-ai/kikoteam/backend/cli/client"
)

var version = "dev"

func main() {
	os.Exit(client.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.LookupEnv, version))
}
