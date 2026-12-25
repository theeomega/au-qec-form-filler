//go:build !windows

package main

import (
	"os"
	"os/exec"
	"runtime"
)

func openCaptchaPreview(path string) bool {
	var command *exec.Cmd
	if runtime.GOOS == "darwin" {
		command = exec.Command("open", path)
	} else {
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return false
		}
		command = exec.Command("xdg-open", path)
	}
	if err := command.Start(); err != nil {
		return false
	}
	go func() { _ = command.Wait() }()
	return true
}
