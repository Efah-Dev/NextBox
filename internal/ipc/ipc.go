// Package ipc is how the interface process talks to the NextBox core
// process: a named pipe that only the same Windows user can open, carrying
// one JSON message per line.
//
//	← {"hello":{"protocol":1,"version":"3.0.0","pid":1234}}      on connecting
//	→ {"id":7,"method":"SelectProfile","params":[42]}            a call
//	← {"id":7,"result":null}                                     its answer
//	← {"id":8,"error":{"code":"NB-APP-000","message":"…"}}       or its failure
//	← {"event":"traffic","data":{"up":1024,"down":4096}}         something changed
//
// The methods are the exported methods of the value the server is made for
// (the App), called by name with their arguments as a JSON array: nothing is
// written by hand for a method on either side. Describe lists them with their
// types, for generating the interface's side.
package ipc

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
)

// Protocol is the version of the messages. An interface only talks to a core
// that speaks the same one (after an update replaced one of the two).
const Protocol = 1

// Hello is the first message of a connection.
type Hello struct {
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
	PID      int    `json:"pid"`
}

// Error is a failed call. Code names the area and the fault ("NB-CORE-012");
// calls that only have a message use CodeGeneric.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// The message as it is shown (see internal/errtext): what failed, why and
	// what can be done, and whether trying again may work. Set for the
	// failure of a method by Explain.
	Title  string `json:"title,omitempty"`
	Detail string `json:"detail,omitempty"`
	Retry  bool   `json:"retry,omitempty"`
}

// Explain, when set, fills in Title, Detail and Retry of a method's failure.
var Explain func(e *Error)

func (e *Error) Error() string { return e.Message }

const (
	CodeGeneric       = "NB-APP-000" // the method failed; Message says why
	CodeUnknownMethod = "NB-IPC-001"
	CodeBadParams     = "NB-IPC-002"
	CodePanic         = "NB-IPC-003"
)

// Coded is implemented by errors that carry their own code.
type Coded interface{ Code() string }

type request struct {
	ID     int64             `json:"id"`
	Method string            `json:"method"`
	Params []json.RawMessage `json:"params"`
}

type message struct {
	Hello  *Hello          `json:"hello,omitempty"`
	ID     int64           `json:"id,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
	Event  string          `json:"event,omitempty"`
	Data   json.RawMessage `json:"data,omitempty"`
}

var errorType = reflect.TypeOf((*error)(nil)).Elem()

// methods maps the callable methods of a value by name.
type methods map[string]reflect.Value

func methodsOf(target any) methods {
	v := reflect.ValueOf(target)
	out := methods{}
	for i := 0; i < v.NumMethod(); i++ {
		out[v.Type().Method(i).Name] = v.Method(i)
	}
	return out
}

// call runs a method with its JSON arguments and returns its JSON result.
func (m methods) call(name string, params []json.RawMessage) (result json.RawMessage, err *Error) {
	fn, ok := m[name]
	if !ok {
		return nil, &Error{Code: CodeUnknownMethod, Message: "unknown method " + name}
	}
	t := fn.Type()
	if t.IsVariadic() || len(params) != t.NumIn() {
		return nil, &Error{Code: CodeBadParams, Message: fmt.Sprintf("%s takes %d arguments, got %d", name, t.NumIn(), len(params))}
	}
	args := make([]reflect.Value, t.NumIn())
	for i := range args {
		arg := reflect.New(t.In(i))
		if e := json.Unmarshal(params[i], arg.Interface()); e != nil {
			return nil, &Error{Code: CodeBadParams, Message: fmt.Sprintf("%s: argument %d: %v", name, i+1, e)}
		}
		args[i] = arg.Elem()
	}
	// a method that panics fails its call, not the core
	defer func() {
		if r := recover(); r != nil {
			result, err = nil, &Error{Code: CodePanic, Message: fmt.Sprintf("%s: %v", name, r)}
		}
	}()
	out := fn.Call(args)
	if n := len(out); n > 0 && out[n-1].Type() == errorType {
		if e, _ := out[n-1].Interface().(error); e != nil {
			code := CodeGeneric
			var coded Coded
			if errors.As(e, &coded) {
				code = coded.Code()
			}
			failed := &Error{Code: code, Message: e.Error()}
			if Explain != nil {
				Explain(failed)
			}
			return nil, failed
		}
		out = out[:n-1]
	}
	if len(out) == 0 {
		return json.RawMessage("null"), nil
	}
	b, e := json.Marshal(out[0].Interface())
	if e != nil {
		return nil, &Error{Code: CodeGeneric, Message: name + ": " + e.Error()}
	}
	return b, nil
}

// Method describes one callable method, for generating the other side.
type Method struct {
	Name   string   `json:"name"`
	Params []string `json:"params"`           // Go types, in order
	Result string   `json:"result,omitempty"` // "" when it returns nothing
	Fails  bool     `json:"fails,omitempty"`  // it can return an error
}

// Describe lists the methods of target that can be called, sorted by name.
func Describe(target any) []Method {
	var out []Method
	for name, fn := range methodsOf(target) {
		t := fn.Type()
		m := Method{Name: name, Params: []string{}}
		for i := 0; i < t.NumIn(); i++ {
			m.Params = append(m.Params, t.In(i).String())
		}
		n := t.NumOut()
		if n > 0 && t.Out(n-1) == errorType {
			m.Fails = true
			n--
		}
		if n > 0 {
			m.Result = t.Out(0).String()
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
