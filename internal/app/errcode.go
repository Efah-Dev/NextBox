package app

import (
	"errors"
	"os"
	"strings"

	"nextbox/internal/core"
)

// Errors that stop a connection carry a code, so that a user can name the
// fault in one word and the interface can say what to do about it. The
// message stays what it was. The codes (the interface explains each one):
//
//	NB-NODE-001  no node is selected
//	NB-NODE-002  the core does not accept the node's settings
//	NB-TUN-001   TUN mode has neither administrator rights nor a usable service
//	NB-CORE-001  sing-box is missing from the core folder
//	NB-CORE-002  the core started but did not answer in time
//	NB-CORE-003  the core exited while starting
//	NB-NET-001   the proxy port is taken by another program
//	NB-CONF-001  the configuration could not be made (rules, DNS, policy groups)
const (
	CodeNoNode      = "NB-NODE-001"
	CodeNodeConfig  = "NB-NODE-002"
	CodeTunRights   = "NB-TUN-001"
	CodeCoreMissing = "NB-CORE-001"
	CodeCoreTimeout = "NB-CORE-002"
	CodeCoreExited  = "NB-CORE-003"
	CodePortInUse   = "NB-NET-001"
	CodeConfig      = "NB-CONF-001"
)

type codedError struct {
	code string
	err  error
}

func (e *codedError) Error() string { return e.err.Error() }
func (e *codedError) Unwrap() error { return e.err }
func (e *codedError) Code() string  { return e.code }

// coded gives err a code, unless it has one already.
func coded(code string, err error) error {
	if err == nil {
		return nil
	}
	var c *codedError
	if errors.As(err, &c) {
		return err
	}
	return &codedError{code, err}
}

// portInUse recognises what sing-box and Windows say when an address is taken.
func portInUse(msg string) bool {
	msg = strings.ToLower(msg)
	return strings.Contains(msg, "address already in use") || strings.Contains(msg, "only one usage of each socket address") ||
		strings.Contains(msg, "forbidden by its access permissions")
}

// codeStart classifies an error of starting the core.
func (a *App) codeStart(err error) error {
	if err == nil {
		return nil
	}
	var notReady *core.NotReadyError
	switch {
	case func() bool { _, e := os.Stat(a.corePath()); return e != nil }():
		return coded(CodeCoreMissing, err)
	case portInUse(err.Error()):
		return coded(CodePortInUse, err)
	case errors.As(err, &notReady):
		return coded(CodeCoreTimeout, err)
	case nodeConfigError(err):
		return coded(CodeNodeConfig, err)
	}
	return coded(CodeCoreExited, err)
}
