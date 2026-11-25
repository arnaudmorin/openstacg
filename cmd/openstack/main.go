// Command openstack is a Go port of python-openstackclient.
package main

import (
	"os"

	"gopenstackclient/internal/app"
	_ "gopenstackclient/internal/svc/all"
)

func main() {
	os.Exit(app.New().Run(os.Args[1:]))
}
