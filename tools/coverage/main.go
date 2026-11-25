// Command coverage prints the commands that have no Go implementation yet.
package main

import (
	"fmt"

	"gopenstackclient/internal/app"
	"gopenstackclient/internal/spec"
	_ "gopenstackclient/internal/svc/all"
)

func main() {
	missing := app.Unimplemented()
	for _, m := range missing {
		fmt.Println(m)
	}
	fmt.Printf("%d/%d commands implemented\n", len(spec.Commands())-len(missing), len(spec.Commands()))
}
