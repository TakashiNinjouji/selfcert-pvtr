// SPDX-License-Identifier: Apache-2.0

// Command selfcert-pvtr will become a Privateer plugin that evaluates
// self-assessment records against Gemara catalogs. It is a placeholder
// until the feasibility spike is complete.
package main

import (
	"fmt"
	"os"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	fmt.Fprintln(os.Stderr, "selfcert-pvtr: not implemented yet; see README.md")
	os.Exit(2)
}
