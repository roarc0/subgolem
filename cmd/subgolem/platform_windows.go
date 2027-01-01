//go:build windows

package main

import "os"

// muteCLibOutput is a no-op on Windows; C library output is not redirected.
func muteCLibOutput() func() { return func() {} }

// openTTY returns stdin on Windows (CON device is not easily openable).
func openTTY() (*os.File, error) { return os.Stdin, nil }
