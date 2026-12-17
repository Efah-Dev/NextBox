// nextbox-ctl calls a running NextBox core from the command line, for
// development and for scripts:
//
//	nextbox-ctl GetState
//	nextbox-ctl SelectProfile 42
//	nextbox-ctl ImportText '"vless://…"' 1
//	nextbox-ctl patch '{"routeMode":"direct"}'      change some settings
//	nextbox-ctl events                              print events as they come
//
// Arguments are JSON values. --pipe=<name> talks to another pipe than the
// current user's.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"nextbox/internal/ipc"
)

func main() {
	args := os.Args[1:]
	pipe := ""
	if len(args) > 0 && strings.HasPrefix(args[0], "--pipe=") {
		pipe, args = strings.TrimPrefix(args[0], "--pipe="), args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: nextbox-ctl [--pipe=name] <Method|patch|events> [json arguments]")
		os.Exit(2)
	}
	if pipe == "" {
		p, err := ipc.PipeName()
		check(err)
		pipe = p
	}
	ctx := context.Background()
	cl, err := ipc.Dial(ctx, pipe)
	check(err)
	defer cl.Close()

	switch args[0] {
	case "events":
		for ev := range cl.Events {
			fmt.Printf("%s %s\n", ev.Name, ev.Data)
		}
	case "patch":
		var state struct {
			Settings map[string]any `json:"settings"`
		}
		check(cl.Call(ctx, "GetState", &state))
		var changes map[string]any
		check(json.Unmarshal([]byte(args[1]), &changes))
		for k, v := range changes {
			state.Settings[k] = v
		}
		check(cl.Call(ctx, "SaveSettings", nil, state.Settings))
	default:
		params := make([]any, 0, len(args)-1)
		for _, a := range args[1:] {
			params = append(params, json.RawMessage(a))
		}
		var result json.RawMessage
		check(cl.Call(ctx, args[0], &result, params...))
		if len(result) > 0 && string(result) != "null" {
			fmt.Println(string(result))
		}
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
