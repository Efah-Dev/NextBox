package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

// Restart starts NextBox again (the tray menu): the new instance waits until
// this one has quit (it holds the single instance lock), and connects again
// when this one was connected.
func (a *App) Restart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{"--wait-parent=" + strconv.Itoa(os.Getpid())}
	if a.isRunning() {
		args = append(args, "--reconnect")
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	a.Quit()
	return nil
}
