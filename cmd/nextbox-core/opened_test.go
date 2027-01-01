package main

import (
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"nextbox/internal/ipc"
)

// running stands for the NextBox that runs already.
type running struct{ opened atomic.Int32 }

func (r *running) Opened() { r.opened.Add(1) }

// A second start tells the NextBox that runs that it was opened; a core
// that is not there, or does not answer as one, costs a moment and nothing
// else (the window is on its way by then).
func TestTellOpened(t *testing.T) {
	pipe := fmt.Sprintf(`\\.\pipe\NextBoxCore-test-%d-%s`, os.Getpid(), t.Name())
	core := &running{}
	srv, err := ipc.Listen(pipe, core, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	defer srv.Close()
	tellOpened(pipe)
	if n := core.opened.Load(); n != 1 {
		t.Errorf("Opened was called %d times", n)
	}

	start := time.Now()
	tellOpened(pipe + "-nobody")
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("a core that is not there held the start up for %v", took)
	}
}

// up stands for a NextBox whose window has drawn its page, or has not.
type up struct{ is atomic.Bool }

func (u *up) WindowUp() bool { return u.is.Load() }

// The updater asks the new version whether its window is up; no NextBox
// there, or one that does not know the question, is a no.
func TestWindowUp(t *testing.T) {
	pipe := fmt.Sprintf(`\\.\pipe\NextBoxCore-test-%d-%s`, os.Getpid(), t.Name())
	core := &up{}
	srv, err := ipc.Listen(pipe, core, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	defer srv.Close()
	if windowUp(pipe) {
		t.Error("up before it said so")
	}
	core.is.Store(true)
	if !windowUp(pipe) {
		t.Error("not up although it said so")
	}
	if windowUp(pipe + "-nobody") {
		t.Error("nobody there, and up")
	}
	older := fmt.Sprintf(`\\.\pipe\NextBoxCore-test-%d-%s-older`, os.Getpid(), t.Name())
	srv2, err := ipc.Listen(older, &running{}, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	go srv2.Serve()
	defer srv2.Close()
	if windowUp(older) {
		t.Error("a NextBox that does not know the question, and up")
	}
}
