// Package mcp serves tools to an AI agent over the Model Context Protocol:
// JSON-RPC, a message a line, on standard input and output. It speaks both
// kinds of it: since 2026-07-28 each request says its version and there is
// no handshake, and before that a client begins with initialize. It knows
// nothing of music or of any language.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
)

// Tool is something an agent can have done.
type Tool struct {
	Name     string
	Does     string // what it is for, as the agent reads it
	Args     []Arg
	Changes  bool // it writes files
	Destroys bool // and may write over one
	Run      func(ctx context.Context, args map[string]any) (text string, failed bool)
}

// Arg is one thing a tool is told.
type Arg struct {
	Name, Type, Does string // Type is string, boolean or integer
	Need             bool
	OneOf            []string
}

// Server is what is served.
type Server struct {
	Name, Version string
	Read          string // what an agent should know before it calls anything
	Tools         []Tool

	one  sync.Mutex // the tools share files, so they take turns
	out  sync.Mutex
	w    io.Writer
	busy sync.Mutex
	stop map[string]context.CancelFunc
}

const modern = "2026-07-28"

var legacy = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// maxLine is the longest message taken.
const maxLine = 8 << 20

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type fault struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Serve answers what comes in on r until it ends, and then stops whatever
// is still being done.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	s.w, s.stop = w, map[string]context.CancelFunc{}
	var doing sync.WaitGroup
	defer doing.Wait()
	defer cancel()
	in := bufio.NewReaderSize(r, 1<<16)
	for {
		line, err := readLine(in)
		if errors.Is(err, errLong) {
			s.reply(nil, nil, &fault{Code: -32600, Message: err.Error()})
			continue
		}
		if len(bytes.TrimSpace(line)) > 0 {
			s.take(ctx, line, &doing)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

var errLong = errors.New("the message is too long")

func readLine(in *bufio.Reader) ([]byte, error) {
	var out []byte
	long := false
	for {
		part, err := in.ReadSlice('\n')
		if !long {
			out = append(out, part...)
		}
		if len(out) > maxLine {
			long, out = true, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err == nil && long {
			return nil, errLong
		}
		return out, err
	}
}

// take answers one message.
func (s *Server) take(ctx context.Context, line []byte, doing *sync.WaitGroup) {
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			s.reply(nil, nil, &fault{Code: -32700, Message: "this is not JSON"})
		} else {
			s.reply(nil, nil, &fault{Code: -32600, Message: "this is not a request"})
		}
		return
	}
	id := string(m.ID)
	if id == "" || id == "null" { // a notification: nothing is said back
		if m.Method == "notifications/cancelled" {
			var p struct {
				ID json.RawMessage `json:"requestId"`
			}
			if json.Unmarshal(m.Params, &p) == nil {
				s.busy.Lock()
				if stop := s.stop[string(p.ID)]; stop != nil {
					stop()
				}
				s.busy.Unlock()
			}
		}
		return
	}
	if m.Method == "" || m.JSONRPC != "2.0" {
		s.reply(m.ID, nil, &fault{Code: -32600, Message: "this is not a request"})
		return
	}
	var p struct {
		Meta map[string]any  `json:"_meta"`
		Name string          `json:"name"`
		Args json.RawMessage `json:"arguments"`
		Want string          `json:"protocolVersion"`
	}
	if len(m.Params) > 0 && json.Unmarshal(m.Params, &p) != nil {
		s.reply(m.ID, nil, &fault{Code: -32602, Message: "its params are not as they should be"})
		return
	}
	now := m.Method == "server/discover" // each request says its version
	if v, ok := p.Meta["io.modelcontextprotocol/protocolVersion"].(string); ok {
		now = true
		if v != modern {
			s.reply(m.ID, nil, &fault{Code: -32022, Message: "Unsupported protocol version",
				Data: map[string]any{"supported": append([]string{modern}, legacy...), "requested": v}})
			return
		}
	}
	answer := func(r map[string]any) {
		if now {
			r["resultType"] = "complete"
			r["_meta"] = map[string]any{"io.modelcontextprotocol/serverInfo": s.info()}
		}
		s.reply(m.ID, r, nil)
	}
	fresh := func(r map[string]any) map[string]any { // it is the same for as long as this runs
		if now {
			r["ttlMs"], r["cacheScope"] = 3600000, "public"
		}
		return r
	}
	switch m.Method {
	case "initialize":
		v := legacy[0]
		if slices.Contains(legacy, p.Want) {
			v = p.Want
		}
		answer(map[string]any{"protocolVersion": v, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": s.info(), "instructions": s.Read})
	case "server/discover":
		answer(fresh(map[string]any{"supportedVersions": append([]string{modern}, legacy...), "capabilities": map[string]any{"tools": map[string]any{}}, "instructions": s.Read}))
	case "ping":
		answer(map[string]any{})
	case "tools/list":
		all := []any{}
		for _, t := range s.Tools {
			all = append(all, t.shown())
		}
		answer(fresh(map[string]any{"tools": all}))
	case "tools/call":
		i := slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == p.Name })
		if i < 0 {
			s.reply(m.ID, nil, &fault{Code: -32602, Message: fmt.Sprintf("there is no tool %q", p.Name)})
			return
		}
		mine, cancel := context.WithCancel(ctx)
		s.busy.Lock()
		s.stop[id] = cancel
		s.busy.Unlock()
		doing.Add(1)
		go func() {
			defer doing.Done()
			text, failed := s.call(mine, s.Tools[i], p.Args)
			gone := mine.Err() != nil
			s.busy.Lock()
			delete(s.stop, id)
			s.busy.Unlock()
			cancel()
			if !gone { // of one called off, nothing more is said
				answer(map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": failed})
			}
		}()
	default:
		s.reply(m.ID, nil, &fault{Code: -32601, Message: "there is no method " + m.Method})
	}
}

// call does it, once what it is told is as the tool says. What is wrong is
// said as the tool's answer, so the agent reads it and can put it right.
func (s *Server) call(ctx context.Context, t Tool, raw json.RawMessage) (text string, failed bool) {
	args := map[string]any{}
	if len(raw) > 0 && json.Unmarshal(raw, &args) != nil {
		return "the arguments are one JSON object", true
	}
	for name, v := range args {
		i := slices.IndexFunc(t.Args, func(a Arg) bool { return a.Name == name })
		if i < 0 {
			return fmt.Sprintf("%s takes no %q", t.Name, name), true
		}
		a, ok := t.Args[i], false
		switch v := v.(type) {
		case string:
			ok = a.Type == "string" && (len(a.OneOf) == 0 || slices.Contains(a.OneOf, v))
		case bool:
			ok = a.Type == "boolean"
		case float64:
			ok = a.Type == "integer" && v == float64(int(v))
		case nil: // as if it was not said
			delete(args, name)
			ok = true
		}
		if !ok {
			want := "of type " + a.Type
			if len(a.OneOf) > 0 {
				want = "one of " + strings.Join(a.OneOf, ", ")
			}
			return fmt.Sprintf("%s: %s has to be %s", t.Name, name, want), true
		}
	}
	for _, a := range t.Args {
		if _, ok := args[a.Name]; a.Need && !ok {
			return fmt.Sprintf("%s needs %s: %s", t.Name, a.Name, a.Does), true
		}
	}
	s.one.Lock()
	defer s.one.Unlock()
	if ctx.Err() != nil {
		return "", true
	}
	return t.Run(ctx, args)
}

func (s *Server) info() map[string]any {
	return map[string]any{"name": s.Name, "version": s.Version}
}

func (t Tool) shown() map[string]any {
	props, need := map[string]any{}, []string{}
	for _, a := range t.Args {
		p := map[string]any{"type": a.Type, "description": a.Does}
		if len(a.OneOf) > 0 {
			p["enum"] = a.OneOf
		}
		props[a.Name] = p
		if a.Need {
			need = append(need, a.Name)
		}
	}
	return map[string]any{"name": t.Name, "description": t.Does,
		"inputSchema": map[string]any{"type": "object", "properties": props, "required": need, "additionalProperties": false},
		"annotations": map[string]any{"readOnlyHint": !t.Changes, "destructiveHint": t.Destroys, "openWorldHint": false}}
}

func (s *Server) reply(id json.RawMessage, result any, f *fault) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	m := map[string]any{"jsonrpc": "2.0", "id": id}
	if f != nil {
		m["error"] = f
	} else {
		m["result"] = result
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b) // ends the line, and writes none inside it
	enc.SetEscapeHTML(false)
	if enc.Encode(m) != nil {
		return
	}
	s.out.Lock()
	defer s.out.Unlock()
	_, _ = s.w.Write(b.Bytes()) // with nobody to read it, the input ends too
}
