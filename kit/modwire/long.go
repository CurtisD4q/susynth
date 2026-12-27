package modwire

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"unicode/utf8"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// A question about a set carries the whole of it, some of them several
// times, and so does the answer. In a module's sandbox reading JSON a byte
// at a time is slow: a song of 100 KB took longer to cross than to work
// out. So the long texts are taken out of the JSON and copied across in
// one go, and encoding/json reads and writes the rest. What crosses is the
// same JSON as ever: either side may do without this.

// long is how many bytes a text has to be to be taken out.
const long = 512

// readQuestion is json.Unmarshal of a question.
func readQuestion(b []byte) (q Question, err error) {
	if short, texts, ok := lift(b); ok && len(texts) > 0 {
		if json.Unmarshal(short, &q) == nil {
			put := 0
			for _, s := range q.texts() {
				if i := placeOf(*s); i >= 0 && i < len(texts) {
					*s = texts[i]
					put++
				}
			}
			if put == len(texts) {
				return q, nil
			}
		}
		q = Question{} // a long text where none is looked for
	}
	err = json.Unmarshal(b, &q)
	return q, err
}

// texts are where a question may have a set, or as long a text.
func (q *Question) texts() []*string {
	out := []*string{&q.Code, &q.Into, &q.Before, &q.Take}
	c := q.Conduct
	if c == nil {
		return out
	}
	out = append(out, &c.Old, &c.Plan)
	if a := c.Asked; a != nil {
		out = append(out, &a.Set, &a.Code, &a.Before.Code, &a.Before.State)
	}
	for i := range c.Tried {
		out = append(out, &c.Tried[i].Code)
	}
	if c.Readied != nil {
		out = append(out, &c.Readied.Code, &c.Readied.State)
	}
	if c.Was != nil {
		out = append(out, &c.Was.Code, &c.Was.State)
	}
	return out
}

// writeAnswer is json.Marshal of an answer, but for how it writes <, > and
// &: as they are.
func writeAnswer(a Answer) ([]byte, error) {
	if c := a.Conducted; c != nil && len(c.Steps) > 0 && reflect.DeepEqual(a, Answer{Conducted: &Conducted{Steps: c.Steps}}) {
		if b, ok := writeSteps(c.Steps); ok {
			return b, nil
		}
	}
	whole := a
	var texts []string
	take := func(s *string) {
		if len(*s) >= long {
			texts = append(texts, *s)
			*s = "\x00" + strconv.Itoa(len(texts)-1)
		}
	}
	// what is taken out of is a copy: the answer's own may be kept by who made it
	take(&a.Text)
	if a.Conducted != nil {
		c := *a.Conducted
		if c.Ready != nil {
			r := *c.Ready
			take(&r.Try)
			take(&r.Played)
			take(&r.Readied.Code)
			take(&r.Readied.State)
			c.Ready = &r
		}
		if c.Readied != nil {
			r := *c.Readied
			take(&r.Code)
			take(&r.State)
			c.Readied = &r
		}
		if len(c.Parts) > 0 {
			c.Parts = append([]string(nil), c.Parts...)
			for i := range c.Parts {
				take(&c.Parts[i])
			}
		}
		a.Conducted = &c
	}
	b, err := json.Marshal(a)
	if err != nil || len(texts) == 0 {
		return b, err
	}
	mark := []byte(`"\u0000`)
	if bytes.Count(b, mark) != len(texts) { // a text of the answer's own looks like one put for another
		return json.Marshal(whole)
	}
	n := len(b)
	for _, t := range texts {
		n += len(t) + len(t)/16
	}
	out := make([]byte, 0, n)
	for range texts {
		i := bytes.Index(b, mark)
		num := b[i+len(mark):]
		end := bytes.IndexByte(num, '"')
		k, err := strconv.Atoi(string(num[:end]))
		if err != nil || k >= len(texts) {
			return json.Marshal(whole)
		}
		out = appendText(append(out, b[:i]...), texts[k])
		b = num[end+1:]
	}
	return append(out, b...), nil
}

// writeSteps is json.Marshal of an answer that is a set's steps and nothing
// else. A set has thousands of them, each with ten things said of it. It is
// not ok for one that cannot be written.
func writeSteps(parts []lang.PartSteps) (_ []byte, ok bool) {
	n := 64
	for _, p := range parts {
		n += 128 + 160*len(p.Steps.Steps)
	}
	b := append(make([]byte, 0, n), `{"conducted":{"steps":[`...)
	ok = true
	number := func(name string, x float64) {
		ok = ok && x-x == 0 // a number, and not without end
		b = strconv.AppendFloat(append(b, name...), x, 'g', -1, 64)
	}
	count := func(name string, x int) { b = strconv.AppendInt(append(b, name...), int64(x), 10) }
	span := func(s lang.Span) {
		count(`{"Line":`, s.Line)
		count(`,"From":`, s.From)
		count(`,"To":`, s.To)
		b = append(appendText(append(b, `,"Text":`...), s.Text), '}')
	}
	for i, p := range parts {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendText(append(b, `{"part":`...), p.Part)
		b = append(b, `,"steps":{"Name":`...)
		span(p.Steps.Name)
		number(`,"Speed":`, p.Steps.Speed)
		count(`,"Fresh":`, p.Steps.Fresh)
		if p.Steps.Steps == nil {
			b = append(b, `,"Steps":null}}`...)
			continue
		}
		b = append(b, `,"Steps":[`...)
		for k, s := range p.Steps.Steps {
			if k > 0 {
				b = append(b, ',')
			}
			number(`{"At":`, s.At)
			count(`,"Note":`, s.Note)
			b = append(b, `,"Span":`...)
			span(s.Span)
			number(`,"Level":`, s.Level)
			number(`,"Beats":`, s.Beats)
			if s.Word != "" {
				b = appendText(append(b, `,"Word":`...), s.Word)
			}
			if s.From != 0 {
				count(`,"From":`, s.From)
			}
			if s.Glide != 0 {
				number(`,"Glide":`, s.Glide)
			}
			b = append(b, '}')
		}
		b = append(b, `]}}`...)
	}
	return append(b, `]}}`...), ok
}

// lift is b, JSON, with each long text in it put as a short one that says
// which of texts it is (placeOf). It is not ok for JSON it does not know
// its way in, which is read as it is.
func lift(b []byte) (short []byte, texts []string, ok bool) {
	if len(b) < long || bytes.Contains(b, []byte(`\u0000`)) {
		return b, nil, true
	}
	from := 0 // what of b is in short
	for i := 0; i < len(b); {
		at := bytes.IndexByte(b[i:], '"')
		if at < 0 {
			break
		}
		start := i + at + 1
		end := textEnd(b, start)
		if end < 0 {
			return nil, nil, false
		}
		if end-start >= long {
			text, ok := readText(b[start:end])
			if !ok {
				return nil, nil, false
			}
			short = append(short, b[from:start]...)
			short = append(append(short, `\u0000`...), strconv.Itoa(len(texts))...)
			from = end
			texts = append(texts, text)
		}
		i = end + 1
	}
	return append(short, b[from:]...), texts, true
}

// placeOf is which text s stands for, or -1.
func placeOf(s string) int {
	if len(s) < 2 || s[0] != 0 {
		return -1
	}
	n, err := strconv.Atoi(s[1:])
	if err != nil {
		return -1
	}
	return n
}

// textEnd is where the quote is that ends the JSON text from start on, or -1.
func textEnd(b []byte, start int) int {
	for i := start; ; {
		at := bytes.IndexByte(b[i:], '"')
		if at < 0 {
			return -1
		}
		i += at
		slashes := 0
		for k := i - 1; k >= start && b[k] == '\\'; k-- {
			slashes++
		}
		if slashes%2 == 0 {
			return i
		}
		i++
	}
}

// readText is what a JSON text says, given without its quotes; not ok for
// one that is not plain (it is read by encoding/json then).
func readText(b []byte) (string, bool) {
	if !utf8.Valid(b) {
		return "", false
	}
	out := make([]byte, 0, len(b))
	for {
		at := bytes.IndexByte(b, '\\')
		if at < 0 {
			at = len(b)
		}
		for _, c := range b[:at] {
			if c < ' ' {
				return "", false
			}
		}
		out = append(out, b[:at]...)
		if at == len(b) {
			return string(out), true
		}
		if at+1 >= len(b) {
			return "", false
		}
		c := b[at+1]
		b = b[at+2:]
		switch c {
		case 'n':
			out = append(out, '\n')
		case 't':
			out = append(out, '\t')
		case 'r':
			out = append(out, '\r')
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case '"', '\\', '/':
			out = append(out, c)
		case 'u':
			if len(b) < 4 {
				return "", false
			}
			n, err := strconv.ParseUint(string(b[:4]), 16, 32)
			if err != nil || n >= 0xd800 && n < 0xe000 { // half of a character
				return "", false
			}
			out = utf8.AppendRune(out, rune(n))
			b = b[4:]
		default:
			return "", false
		}
	}
}

// appendText adds s to b as a JSON text, in its quotes.
func appendText(b []byte, s string) []byte {
	const hex = "0123456789abcdef"
	b = append(b, '"')
	if !utf8.ValidString(s) {
		s = string([]rune(s)) // what is no character is U+FFFD, as encoding/json has it
	}
	from := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= ' ' && c != '"' && c != '\\' {
			continue
		}
		b = append(b, s[from:i]...)
		from = i + 1
		switch c {
		case '\n':
			b = append(b, '\\', 'n')
		case '\t':
			b = append(b, '\\', 't')
		case '"', '\\':
			b = append(b, '\\', c)
		default:
			b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
		}
	}
	return append(append(b, s[from:]...), '"')
}
