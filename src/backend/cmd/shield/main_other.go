//go:build !linux

// proxvn-shield needs Linux nftables; on other systems it only explains that.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "proxvn-shield runs on Linux only (it manages an nftables table)")
	os.Exit(2)
}
