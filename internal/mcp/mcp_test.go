package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

const now = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

func TestSpeaksBothKinds(t *testing.T) {
	began, stopped := make(chan bool, 2), make(chan bool, 2)
	s := &Server{Name: "x", Version: "1", Read: "read me", Tools: []Tool{
		{Name: "echo", Args: []Arg{{Name: "say", Type: "string", Need: true}, {Name: "how", Type: "string", OneOf: []string{"loud", "soft"}}, {Name: "n", Type: "integer"}},
			Run: func(_ context.Context, a map[string]any) (string, bool) { return a["say"].(string), a["say"] == "bad" }},
		{Name: "wait", Run: func(ctx context.Context, _ map[string]any) (string, bool) {
			began <- true
			<-ctx.Done()
			stopped <- true
			return "", true
		}},
	}}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- s.Serve(context.Background(), inR, outW) }()
	out := bufio.NewReader(outR)
	say := func(l string) { _, _ = io.WriteString(inW, l+"\n") }
	for _, c := range []struct{ ask, want, not string }{
		{`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + now + `}}`, `"supportedVersions":["2026-07-28","2025-11-25"`, `"error"`},
		{`{"jsonrpc":"2.0","id":"a","method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, `"protocolVersion":"2025-06-18"`, `resultType`},
		{`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`, `"protocolVersion":"2025-11-25"`, `"error"`},
		{`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{` + now + `}}`, `"ttlMs":3600000`, `"error"`},
		{`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`, `"required":["say"]`, `ttlMs`},
		{`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"echo","arguments":{"say":"two\nlines <b>"},` + now + `}}`, `"resultType":"complete"`, `"isError":true`},
		{`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"say":"bad"}}}`, `"isError":true`, `"error"`},
		{`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo"}}`, `echo needs say`, `"error"`},
		{`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"say":"x","how":"odd"}}}`, `one of loud, soft`, `"error"`},
		{`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"say":"x","n":1.5}}}`, `of type integer`, `"error"`},
		{`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"say":"x","z":1}}}`, `takes no \"z\"`, `"error"`},
		{`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"none"}}`, `-32602`, `"result"`},
		{`{"jsonrpc":"2.0","id":6,"method":"none"}`, `-32601`, `"result"`},
		{`{"jsonrpc":"2.0","id":6,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}`, `-32022`, `"result"`},
		{`not json`, `-32700`, `"result"`},
		{`[1]`, `-32600`, `"result"`},
		{strings.Repeat("x", maxLine+9), `-32600`, `"result"`},
	} {
		say(`{"jsonrpc":"2.0","method":"notifications/initialized"}`) // nothing is said to it
		say("")
		go say(c.ask)
		got, err := out.ReadString('\n')
		if err != nil || !json.Valid([]byte(got)) || !strings.Contains(got, c.want) || strings.Contains(got, c.not) {
			t.Errorf("%.120s: %v\n%s", c.ask, err, got)
		}
	}
	// one called off stops, and nothing is said of it
	say(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"wait"}}`)
	<-began
	say(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7}}`)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("it went on")
	}
	go say(`{"jsonrpc":"2.0","id":8,"method":"ping"}`)
	if got, _ := out.ReadString('\n'); !strings.Contains(got, `"id":8`) {
		t.Errorf("after one called off: %s", got)
	}
	// the end of the input is the end, whatever is being done
	say(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"wait"}}`)
	inW.Close()
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it did not end")
	}
}
