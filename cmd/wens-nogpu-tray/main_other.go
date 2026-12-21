//go:build !windows

// Command wens-nogpu-tray is the Windows notification-area front end for
// wens-nogpu. On other systems it only explains that.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "wens-nogpu-tray runs on Windows only; use the wens-nogpu command line here.")
	os.Exit(1)
}
