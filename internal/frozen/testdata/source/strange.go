//go:build strange

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// more is some JSON with what nobody knows in every place where something may be
// added: a field in each object, an ability, a kind of event before and after each
// that there is, and a kind of option.
func more(b []byte) []byte {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return b
	}
	out, err := json.Marshal(added(v, ""))
	if err != nil {
		return b
	}
	return out
}

func added(v any, in string) any {
	switch v := v.(type) {
	case map[string]any:
		for name, x := range v {
			v[name] = added(x, name)
		}
		if n, ok := v["most"].(json.Number); ok { // there is to be room for what is added to the answer
			if most, _ := n.Int64(); most > 1 {
				v["most"] = most / 2
			}
		}
		v["later"] = map[string]any{"deep": []any{1, "two", nil, true}}
	case []any:
		var out []any
		for _, x := range v {
			e, _ := x.(map[string]any)
			if in == "events" || in == "notes" && e["kind"] != nil {
				out = append(out, map[string]any{"kind": "later", "slot": 0, "at": e["at"], "part": e["part"], "later": "x"})
			}
			out = append(out, added(x, ""))
		}
		switch in {
		case "options":
			out = append(out, map[string]any{"name": "level", "value": 0.01, "type": "later", "text": "x", "later": 1})
		case "can":
			out = append(out, "later")
		}
		return out
	}
	return v
}

// filters add it to the JSON of each line, on its way in and on its way out.
func filters(in io.Reader, out io.Writer) (io.Reader, io.Writer) {
	r, w := io.Pipe()
	go func() {
		sc := bufio.NewScanner(in)
		sc.Buffer(make([]byte, 64<<10), 32<<20)
		for sc.Scan() {
			io.WriteString(w, line(sc.Text())+"\n")
		}
		w.CloseWithError(io.EOF)
	}()
	return r, lines{out}
}

type lines struct{ out io.Writer }

// Write is given one whole line at a time.
func (l lines) Write(b []byte) (int, error) {
	_, err := io.WriteString(l.out, line(strings.TrimSuffix(string(b), "\n"))+"\n")
	return len(b), err
}

func line(s string) string {
	f := strings.Split(s, "\t")
	if last := f[len(f)-1]; f[0] == "names" && strings.HasPrefix(last, "[") { // the effects', in the form that has room for more
		f[len(f)-1] = `{"effects":` + last + `}`
	}
	if last := f[len(f)-1]; strings.HasPrefix(last, "{") || strings.HasPrefix(last, "[{") {
		f[len(f)-1] = string(more([]byte(last)))
	}
	return strings.Join(f, "\t")
}
