//go:build windows

package ipc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

type calc struct {
	mu    sync.Mutex
	saved []string
}

type point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func (c *calc) Add(a, b int) int           { return a + b }
func (c *calc) Move(p point, dx int) point { return point{p.X + dx, p.Y} }
func (c *calc) Save(s string)              { c.mu.Lock(); c.saved = append(c.saved, s); c.mu.Unlock() }
func (c *calc) Fail() error                { return errors.New("no such node") }
func (c *calc) Div(a, b int) (int, error)  { return a / b, nil } // panics for b == 0
func (c *calc) Slow(ms int) string         { time.Sleep(time.Duration(ms) * time.Millisecond); return "done" }

//lint:ignore U1000 only there to show that an unexported method cannot be called
func (c *calc) hidden() string              { return "not callable" }
func (c *calc) Sum(nums ...int) (total int) { return } // variadic: not callable

func pipe(t *testing.T) string {
	return fmt.Sprintf(`\\.\pipe\NextBoxCore-test-%d-%s`, os.Getpid(), t.Name())
}

func start(t *testing.T) (*Server, *Client) {
	t.Helper()
	path := pipe(t)
	srv, err := Listen(path, &calc{}, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	t.Cleanup(srv.Close)
	cl, err := Dial(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	return srv, cl
}

func TestCalls(t *testing.T) {
	_, cl := start(t)
	ctx := context.Background()
	if cl.Hello.Protocol != Protocol || cl.Hello.Version != "9.9.9" || cl.Hello.PID != os.Getpid() {
		t.Fatalf("hello = %+v", cl.Hello)
	}
	var sum int
	if err := cl.Call(ctx, "Add", &sum, 2, 40); err != nil || sum != 42 {
		t.Fatalf("Add = %d, %v", sum, err)
	}
	var p point
	if err := cl.Call(ctx, "Move", &p, point{1, 2}, 5); err != nil || p != (point{6, 2}) {
		t.Fatalf("Move = %+v, %v", p, err)
	}
	if err := cl.Call(ctx, "Save", nil, "x"); err != nil {
		t.Fatal(err)
	}

	var e *Error
	if err := cl.Call(ctx, "Fail", nil); !errors.As(err, &e) || e.Code != CodeGeneric || e.Message != "no such node" {
		t.Errorf("Fail: %v", err)
	}
	for method, want := range map[string]string{"Nope": CodeUnknownMethod, "hidden": CodeUnknownMethod, "Sum": CodeBadParams} {
		if err := cl.Call(ctx, method, nil); !errors.As(err, &e) || e.Code != want {
			t.Errorf("%s: %v, want %s", method, err, want)
		}
	}
	if err := cl.Call(ctx, "Add", nil, 1); !errors.As(err, &e) || e.Code != CodeBadParams {
		t.Errorf("too few arguments: %v", err)
	}
	if err := cl.Call(ctx, "Add", nil, "one", 2); !errors.As(err, &e) || e.Code != CodeBadParams {
		t.Errorf("a wrong type: %v", err)
	}
	// a method that panics fails its call; the server goes on
	if err := cl.Call(ctx, "Div", nil, 1, 0); !errors.As(err, &e) || e.Code != CodePanic {
		t.Errorf("Div by zero: %v", err)
	}
	if err := cl.Call(ctx, "Add", &sum, 1, 1); err != nil || sum != 2 {
		t.Fatalf("after a panic: %d, %v", sum, err)
	}
}

// A slow call does not hold up the calls after it.
func TestCallsDoNotWaitForEachOther(t *testing.T) {
	_, cl := start(t)
	slow := make(chan error, 1)
	go func() { slow <- cl.Call(context.Background(), "Slow", nil, 800) }()
	time.Sleep(50 * time.Millisecond)
	began := time.Now()
	var sum int
	if err := cl.Call(context.Background(), "Add", &sum, 1, 2); err != nil || sum != 3 {
		t.Fatal(sum, err)
	}
	if d := time.Since(began); d > 400*time.Millisecond {
		t.Errorf("a quick call waited %v for a slow one", d)
	}
	if err := <-slow; err != nil {
		t.Fatal(err)
	}
}

func TestEvents(t *testing.T) {
	srv, cl := start(t)
	// the server knows the client once it has answered a call
	if err := cl.Call(context.Background(), "Add", nil, 0, 0); err != nil {
		t.Fatal(err)
	}
	srv.Emit("traffic", map[string]int{"up": 1, "down": 2})
	srv.Emit("profiles")
	for _, want := range []string{"traffic", "profiles"} {
		select {
		case ev := <-cl.Events:
			if ev.Name != want || (want == "traffic" && string(ev.Data) != `{"down":2,"up":1}`) {
				t.Errorf("event %s %s, want %s", ev.Name, ev.Data, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no %s event", want)
		}
	}
}

// One core per user: a second one finds the pipe taken.
func TestSecondServer(t *testing.T) {
	path := pipe(t)
	srv, err := Listen(path, &calc{}, "1")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if _, err := Listen(path, &calc{}, "1"); !errors.Is(err, ErrRunning) {
		t.Errorf("second Listen: %v, want ErrRunning", err)
	}
}

// An interface that stops reading is dropped; the server and the other
// interfaces are not held up.
func TestSlowClientIsDropped(t *testing.T) {
	srv, cl := start(t)
	if err := cl.Call(context.Background(), "Add", nil, 0, 0); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 32<<10)
	began := time.Now()
	for i := 0; i < queued*4; i++ {
		srv.Emit("logs", big) // nobody drains cl.Events fast enough for all of this
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Errorf("emitting waited %v for the client", d)
	}
}

func TestDescribe(t *testing.T) {
	got := map[string]Method{}
	for _, m := range Describe(&calc{}) {
		got[m.Name] = m
	}
	if m := got["Div"]; len(m.Params) != 2 || m.Params[0] != "int" || m.Result != "int" || !m.Fails {
		t.Errorf("Div = %+v", m)
	}
	if m := got["Save"]; m.Result != "" || m.Fails || len(m.Params) != 1 || m.Params[0] != "string" {
		t.Errorf("Save = %+v", m)
	}
	if m := got["Move"]; m.Params[0] != "ipc.point" || m.Result != "ipc.point" {
		t.Errorf("Move = %+v", m)
	}
	if _, ok := got["hidden"]; ok {
		t.Error("an unexported method is listed")
	}
}
