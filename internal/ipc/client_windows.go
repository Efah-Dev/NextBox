//go:build windows

package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
)

// Client is the interface's end of the pipe, in Go: for tests, and for
// command-line tools that talk to a running core.
type Client struct {
	Hello Hello
	// Events receives the core's events; it is closed when the connection ends.
	Events chan Event

	c    net.Conn
	wmu  sync.Mutex
	mu   sync.Mutex
	next int64
	wait map[int64]chan message
}

// Event is something the core says changed.
type Event struct {
	Name string
	Data json.RawMessage
}

// Dial connects to the core's pipe and reads its hello.
func Dial(ctx context.Context, path string) (*Client, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	nc, err := winio.DialPipeContext(ctx, path)
	if err != nil {
		return nil, err
	}
	cl := &Client{c: nc, Events: make(chan Event, 256), wait: map[int64]chan message{}}
	sc := bufio.NewScanner(nc)
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	nc.SetReadDeadline(time.Now().Add(3 * time.Second))
	var first message
	if !sc.Scan() || json.Unmarshal(sc.Bytes(), &first) != nil || first.Hello == nil {
		nc.Close()
		return nil, errors.New("the pipe did not answer as a NextBox core")
	}
	nc.SetReadDeadline(time.Time{})
	cl.Hello = *first.Hello
	if cl.Hello.Protocol != Protocol {
		nc.Close()
		return nil, errors.New("the NextBox core speaks another protocol version: restart NextBox to finish its update")
	}
	go cl.read(sc)
	return cl, nil
}

func (cl *Client) read(sc *bufio.Scanner) {
	for sc.Scan() {
		var m message
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		if m.Event != "" {
			select {
			case cl.Events <- Event{m.Event, m.Data}:
			default: // nobody reads the events: they are not kept
			}
			continue
		}
		cl.mu.Lock()
		ch := cl.wait[m.ID]
		delete(cl.wait, m.ID)
		cl.mu.Unlock()
		if ch != nil {
			ch <- m
		}
	}
	cl.mu.Lock()
	for id, ch := range cl.wait {
		ch <- message{ID: id, Error: &Error{Code: CodeGeneric, Message: "the connection to the NextBox core was lost"}}
		delete(cl.wait, id)
	}
	cl.mu.Unlock()
	close(cl.Events)
}

// Call calls a method and decodes its result into result (nil to ignore it).
func (cl *Client) Call(ctx context.Context, method string, result any, params ...any) error {
	raw := make([]json.RawMessage, 0, len(params))
	for _, p := range params {
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		raw = append(raw, b)
	}
	cl.mu.Lock()
	cl.next++
	id := cl.next
	ch := make(chan message, 1)
	cl.wait[id] = ch
	cl.mu.Unlock()
	line, _ := json.Marshal(request{ID: id, Method: method, Params: raw})
	cl.wmu.Lock()
	_, err := cl.c.Write(append(line, '\n'))
	cl.wmu.Unlock()
	if err != nil {
		cl.mu.Lock()
		delete(cl.wait, id)
		cl.mu.Unlock()
		return err
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return m.Error
		}
		if result != nil && len(m.Result) > 0 {
			return json.Unmarshal(m.Result, result)
		}
		return nil
	case <-ctx.Done():
		cl.mu.Lock()
		delete(cl.wait, id)
		cl.mu.Unlock()
		return ctx.Err()
	}
}

func (cl *Client) Close() { cl.c.Close() }
