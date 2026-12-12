package main

import (
	"os"

	"github.com/arnaudmorin/openstacg/internal/cli"
	_ "github.com/arnaudmorin/openstacg/internal/svc/all"
	_ "github.com/arnaudmorin/openstacg/internal/web"
)

var version = "dev"

func main() {
	cli.Version = version
	os.Exit(cli.Main(os.Args[1:]))
}
