// Command openvpn-signer keeps the key of the certificate authority in a container of its own. It is a
// program of its own as well, so that nothing but the standard library of Go runs beside the key.
package main

import (
	"os"

	"github.com/OZON08/openvpn-ui/lib/signer"
)

func main() { os.Exit(signer.Main(os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr)) }
