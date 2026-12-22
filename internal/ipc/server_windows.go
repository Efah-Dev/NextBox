//go:build windows

package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// PipeName is the core's pipe for the current Windows user: each user has a
// core, and a pipe, of their own.
func PipeName() (string, error) {
	sid, err := currentSID()
	if err != nil {
		return "", err
	}
	return `\\.\pipe\NextBoxCore-` + sid, nil
}

func currentSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// ErrRunning: another core of this user already has the pipe.
var ErrRunning = errors.New("the NextBox core is already running")

// Server answers the calls of the interfaces connected to it and sends them
// the events.
type Server struct {
	methods methods
	hello   Hello
	ln      net.Listener

	mu    sync.Mutex
	conns map[*conn]struct{}
	// OnClients is told how many interfaces are connected, whenever that changes.
	OnClients func(n int)
}

// Listen opens the pipe (path, see PipeName) for target's methods. Only the
// current user and the system may connect; nobody over the network.
func Listen(path string, target any, version string) (*Server, error) {
	sid, err := currentSID()
	if err != nil {
		return nil, err
	}
	ln, err := winio.ListenPipe(path, &winio.PipeConfig{
		SecurityDescriptor: "D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;" + sid + ")",
		InputBufferSize:    64 << 10,
		OutputBufferSize:   64 << 10,
	})
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_PIPE_BUSY) {
			return nil, ErrRunning
		}
		return nil, err
	}
	return &Server{
		methods: methodsOf(target),
		hello:   Hello{Protocol: Protocol, Version: version, PID: os.Getpid()},
		ln:      ln,
		conns:   map[*conn]struct{}{},
	}, nil
}

// Serve accepts connections until Close.
func (s *Server) Serve() error {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			if errors.Is(err, winio.ErrPipeListenerClosed) {
				return nil
			}
			return err
		}
		go s.handle(c)
	}
}

// Close stops accepting and drops every connection.
func (s *Server) Close() {
	s.ln.Close()
	s.mu.Lock()
	for c := range s.conns {
		c.close()
	}
	s.mu.Unlock()
}

// Clients is the number of interfaces connected now.
func (s *Server) Clients() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

// Emit sends an event to every interface. It never waits for one: an
// interface that does not read is dropped (it connects again and asks for
// the state anew).
func (s *Server) Emit(event string, data ...any) {
	var raw json.RawMessage
	if len(data) > 0 {
		b, err := json.Marshal(data[0])
		if err != nil {
			return
		}
		raw = b
	}
	line, _ := json.Marshal(message{Event: event, Data: raw})
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		c.send(line)
	}
}

// conn is one interface. Its messages are written by one goroutine, from a
// queue, so that neither an answer nor an event waits for a slow reader.
type conn struct {
	net.Conn
	out  chan []byte
	once sync.Once
}

const queued = 512 // messages waiting for one interface before it is dropped

func (c *conn) send(line []byte) {
	select {
	case c.out <- line:
	default:
		c.close()
	}
}

func (c *conn) close() { c.once.Do(func() { c.Conn.Close() }) }

func (s *Server) handle(nc net.Conn) {
	c := &conn{Conn: nc, out: make(chan []byte, queued)}
	defer c.close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case line := <-c.out:
				c.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if _, err := c.Write(append(line, '\n')); err != nil {
					c.close()
					return
				}
			case <-done:
				return
			}
		}
	}()
	hello, _ := json.Marshal(message{Hello: &s.hello})
	c.send(hello)

	s.mu.Lock()
	s.conns[c] = struct{}{}
	n := len(s.conns)
	s.mu.Unlock()
	if s.OnClients != nil {
		s.OnClients(n)
	}
	defer func() {
		s.mu.Lock()
		delete(s.conns, c)
		n := len(s.conns)
		s.mu.Unlock()
		if s.OnClients != nil {
			s.OnClients(n)
		}
	}()

	sc := bufio.NewScanner(nc)
	sc.Buffer(make([]byte, 64<<10), 64<<20) // a pasted subscription can be large
	for sc.Scan() {
		var req request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil || req.Method == "" {
			line, _ := json.Marshal(message{ID: req.ID, Error: &Error{Code: CodeBadParams, Message: "bad request"}})
			c.send(line)
			continue
		}
		// each call on its own: connecting takes seconds, and the rest must not wait
		go func() {
			result, cerr := s.methods.call(req.Method, req.Params)
			line, _ := json.Marshal(message{ID: req.ID, Result: result, Error: cerr})
			c.send(line)
		}()
	}
}
