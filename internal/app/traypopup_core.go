//go:build nextbox_core

package app

import (
	"errors"
	"io/fs"
	"sync/atomic"
)

// The core process has no menu window: the interface process draws the tray
// menu (openTrayMenu sends it "tray-menu"). This is what the tray code
// shares with the Wails build, doing nothing.
type trayPopup struct {
	onMessage func(msg string)
	files     fs.FS
	log       func(string)
	failed    bool
	open      atomic.Bool
}

func (p *trayPopup) Show(string) error { return errors.New("no menu window in the core process") }
func (p *trayPopup) Update(string)     {}
func (p *trayPopup) Live(string)       {}
func (p *trayPopup) Hide()             {}
