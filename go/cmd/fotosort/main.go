// Command fotosort sorts photos and videos into one folder per event.
package main

import (
	"os"

	"github.com/benascode/fotosort/go/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
