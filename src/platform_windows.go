//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// openExternal opens an https link in the default browser.
func openExternal(u string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	hideWindow(cmd)
	return cmd.Start()
}

// launchInstaller starts a verified MSI or EXE installer. Windows shows its own UAC prompt when the installer asks for it.
func launchInstaller(path, format string) error {
	var cmd *exec.Cmd
	if format == "msi" {
		cmd = exec.Command("msiexec", "/i", path)
	} else {
		cmd = exec.Command(path)
	}
	return cmd.Start()
}

// openFolder shows a verified download in File Explorer.
func openFolder(path string) error {
	return exec.Command("explorer", "/select,", path).Start()
}

// edgeProfileDir is a browser profile used only by the store window, so the Edge process the
// store starts keeps running until that window closes instead of handing off to a running Edge.
func edgeProfileDir() string {
	return filepath.Join(dataRoot(), "edge-window")
}

// openAppWindow opens the store in a Microsoft Edge app window, which ships with Windows 10 and 11.
// It returns the started Edge process so the store can exit when the window closes.
func openAppWindow(u string) (*exec.Cmd, error) {
	candidates := []string{}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if b := os.Getenv(env); b != "" {
			candidates = append(candidates, b+`\Microsoft\Edge\Application\msedge.exe`)
		}
	}
	if p, err := exec.LookPath("msedge"); err == nil {
		candidates = append(candidates, p)
	}
	for _, c := range candidates {
		if _, err := exec.LookPath(c); err == nil {
			profile := edgeProfileDir()
			_ = os.MkdirAll(profile, 0o755)
			cmd := exec.Command(c, "--app="+u, "--window-size=1280,860", "--user-data-dir="+profile,
				"--no-first-run", "--no-default-browser-check")
			if err := cmd.Start(); err != nil {
				return nil, err
			}
			return cmd, nil
		}
	}
	return nil, openExternal(u)
}

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW  = kernel32.NewProc("CreateMutexW")
	procAttachConsole = kernel32.NewProc("AttachConsole")
)

// singleInstance returns false when another copy of the store already runs.
func singleInstance() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\CyberdeckAppStoreWindows`)
	_, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	return err != syscall.ERROR_ALREADY_EXISTS
}

// attachParentConsole lets --version and other command-line options print when the windowed exe runs from a terminal.
func attachParentConsole() {
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	r, _, _ := procAttachConsole.Call(attachParentProcess)
	if r == 0 {
		return
	}
	if f, err := syscall.Open("CONOUT$", syscall.O_RDWR, 0); err == nil {
		_ = f
	}
}
