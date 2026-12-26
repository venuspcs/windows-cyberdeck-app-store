//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

func hideWindow(cmd *exec.Cmd) {}

func openExternal(u string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", u).Start()
	}
	return exec.Command("xdg-open", u).Start()
}

func launchInstaller(path, format string) error { return openFolder(path) }

func openFolder(path string) error { return exec.Command("xdg-open", path).Start() }

func openAppWindow(u string) (*exec.Cmd, error) { return nil, openExternal(u) }

func singleInstance() bool { return true }

func attachParentConsole() {}
