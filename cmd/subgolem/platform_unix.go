//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// detachProcess sets the command to run in its own process group (Unix).
func detachProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// muteCLibOutput redirects stdout and stderr fds to /dev/null for the duration
// of the TUI so that C library diagnostics (whisper, ggml) don't corrupt the display.
// bubbletea owns its own terminal handle (via /dev/tty) so the TUI is unaffected.
func muteCLibOutput() func() {
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return func() {}
	}
	null := int(devNull.Fd())

	savedOut, errOut := syscall.Dup(1)
	savedErr, errErr := syscall.Dup(2)

	if errOut == nil {
		syscall.Dup2(null, 1) //nolint:errcheck
	}
	if errErr == nil {
		syscall.Dup2(null, 2) //nolint:errcheck
	}
	devNull.Close()

	return func() {
		if errOut == nil {
			syscall.Dup2(savedOut, 1) //nolint:errcheck
			syscall.Close(savedOut)
		}
		if errErr == nil {
			syscall.Dup2(savedErr, 2) //nolint:errcheck
			syscall.Close(savedErr)
		}
	}
}

// openTTY opens the controlling terminal for direct TUI I/O.
func openTTY() (*os.File, error) {
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}
