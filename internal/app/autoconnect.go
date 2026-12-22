package app

// Connecting without being asked (打开时自动连接): when NextBox is started by
// the user, and when the user starts it again while it sits in the tray.
// Nobody waits for the answer of such a connect, so a failure is kept and
// told to the interface, which shows it where a failed 连接 shows its own.

import (
	"errors"

	"nextbox/internal/errtext"
	"nextbox/internal/i18n"
	"nextbox/internal/ipc"
)

// ConnectFailed is why a connect NextBox made by itself did not work, in the
// words a failed call has for the interface (ipc.Error): the event
// "auto-connect-failed" carries it, and StateInfo.AutoConnectFailed keeps it
// until a connect works or the user disconnects.
type ConnectFailed struct {
	Code    string `json:"code"` // "NB-…", see errcode.go
	Message string `json:"message"`
	// what it means, as for the failure of a call (internal/errtext)
	Title  string `json:"title,omitempty"`
	Detail string `json:"detail,omitempty"`
	Retry  bool   `json:"retry,omitempty"`
}

// hasTarget reports whether there is something to connect to: a selected
// node, or a policy group used in its place (its first member then stands in
// for the node, see startLocked).
func (a *App) hasTarget() bool {
	return a.store.SelectedID() != 0 || a.store.SelectedPolicy() != 0
}

// connectByItself connects for 打开时自动连接. A failure is logged, kept and
// told to the interface: without that the home page would only be "not
// connected", with nothing to say why.
func (a *App) connectByItself() {
	err := a.connect()
	if err == nil {
		a.forgetAutoFail()
		return
	}
	a.log(i18n.T("自动连接失败: ") + err.Error())
	f := &ConnectFailed{Code: ipc.CodeGeneric, Message: err.Error()}
	var withCode ipc.Coded
	if errors.As(err, &withCode) {
		f.Code = withCode.Code()
	}
	told := errtext.Explain(f.Message)
	f.Title, f.Detail, f.Retry = told.Title, told.Detail, told.Retry
	a.mu.Lock()
	// an interface that is not there yet, or has not drawn its page, hears of
	// it when it says it is ready (UIReady)
	a.autoFail, a.autoTold = f, a.uiUp.Load()
	a.mu.Unlock()
	a.emit("auto-connect-failed", f)
	a.emitState()
}

// tellAutoFail tells an interface that has just come up of a failure it
// was not there for, once.
func (a *App) tellAutoFail() {
	a.mu.Lock()
	f := a.autoFail
	tell := f != nil && !a.autoTold
	if tell {
		a.autoTold = true
	}
	a.mu.Unlock()
	if tell {
		a.emit("auto-connect-failed", f)
	}
}

// forgetAutoFail drops the kept failure: a connect is made anew (its own
// answer says how that went), or the user disconnected.
func (a *App) forgetAutoFail() {
	a.mu.Lock()
	a.autoFail, a.autoTold = nil, false
	a.mu.Unlock()
}

// Opened is called when the user starts NextBox while it is running already
// (a second start of NextBox.exe, see cmd/nextbox-core). With 打开时自动连接
// on that connects, as the first start does, unless NextBox is connected or
// connecting. Showing the window from the tray icon is not opening NextBox:
// it does not call this.
func (a *App) Opened() {
	if !a.store.Settings().ConnectOnStart || a.store.Locked() || !a.hasTarget() {
		return
	}
	if a.isRunning() || a.connecting.Load() > 0 || !a.opening.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.opening.Store(false)
		a.connectByItself()
	}()
}
