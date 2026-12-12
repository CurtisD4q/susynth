package glicolvm

import (
	"errors"
	"math"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
)

// glicol.org runs ##...# in the code as JavaScript and puts its value in
// its place: ~pit: ~gate >> mul ##Math.pow(2, (60-69)/12) * 440#. What it
// is used for is arithmetic, so that is what is worked out here: numbers,
// + - * / % **, brackets, and Math's functions and constants. Anything else
// (statements, variables, strings) is left in the code, where Glicol
// refuses it and the person is told to put its value in its place.
var jsExpr = regexp.MustCompile(`(?s)##.*?#`)

// withJS puts the value of each ##...# that is arithmetic in its place.
func withJS(code string) string {
	if !strings.Contains(code, "##") {
		return code
	}
	return jsExpr.ReplaceAllStringFunc(code, func(m string) string {
		src := strings.ReplaceAll(m, "#", "")
		if strings.ContainsAny(src, "\n;") { // a script with statements, not a value
			return m
		}
		v, err := evalJS(src)
		if err != nil {
			return m
		}
		return jsNumber(v)
	})
}

// jsNumber writes a number as JavaScript's String(n) does.
func jsNumber(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0:
		return "0"
	}
	if a := math.Abs(v); a >= 1e21 || a < 1e-6 {
		s := strconv.FormatFloat(v, 'e', -1, 64) // 1e-07 here, 1e-7 in JavaScript
		mant, exp, _ := strings.Cut(s, "e")
		sign, digits := exp[:1], strings.TrimLeft(exp[1:], "0")
		return mant + "e" + sign + digits
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

var errNotArithmetic = errors.New("not arithmetic")

// evalJS works out an arithmetic JavaScript expression.
func evalJS(src string) (float64, error) {
	p := &jsParser{src: src}
	v, err := p.expr()
	if err != nil {
		return 0, err
	}
	p.space()
	if p.pos != len(p.src) {
		return 0, errNotArithmetic
	}
	return v, nil
}

type jsParser struct {
	src string
	pos int
}

func (p *jsParser) space() {
	for p.pos < len(p.src) && strings.IndexByte(" \t\r", p.src[p.pos]) >= 0 {
		p.pos++
	}
}

// eat takes s if it comes next.
func (p *jsParser) eat(s string) bool {
	p.space()
	if strings.HasPrefix(p.src[p.pos:], s) {
		p.pos += len(s)
		return true
	}
	return false
}

// expr: term (('+' | '-') term)*
func (p *jsParser) expr() (float64, error) {
	v, err := p.term()
	for err == nil {
		switch {
		case p.eat("+"):
			var w float64
			w, err = p.term()
			v += w
		case p.eat("-"):
			var w float64
			w, err = p.term()
			v -= w
		default:
			return v, nil
		}
	}
	return 0, err
}

// term: power (('*' | '/' | '%') power)*
func (p *jsParser) term() (float64, error) {
	v, err := p.power()
	for err == nil {
		var w float64
		switch {
		case p.peek("**"):
			return v, nil
		case p.eat("*"):
			w, err = p.power()
			v *= w
		case p.eat("/"):
			w, err = p.power()
			v /= w
		case p.eat("%"):
			w, err = p.power()
			v = math.Mod(v, w)
		default:
			return v, nil
		}
	}
	return 0, err
}

func (p *jsParser) peek(s string) bool {
	p.space()
	return strings.HasPrefix(p.src[p.pos:], s)
}

// power: unary ('**' power)?, right to left, as in JavaScript
func (p *jsParser) power() (float64, error) {
	v, err := p.unary()
	if err != nil {
		return 0, err
	}
	if p.eat("**") {
		w, err := p.power()
		if err != nil {
			return 0, err
		}
		return math.Pow(v, w), nil
	}
	return v, nil
}

// unary: ('-' | '+') unary | primary
func (p *jsParser) unary() (float64, error) {
	switch {
	case p.eat("-"):
		v, err := p.unary()
		return -v, err
	case p.eat("+"):
		return p.unary()
	}
	return p.primary()
}

var jsMath1 = map[string]func(float64) float64{
	"abs": math.Abs, "ceil": math.Ceil, "floor": math.Floor, "trunc": math.Trunc,
	"sqrt": math.Sqrt, "cbrt": math.Cbrt, "exp": math.Exp, "log": math.Log,
	"log2": math.Log2, "log10": math.Log10, "sin": math.Sin, "cos": math.Cos,
	"tan": math.Tan, "asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
	"round": func(x float64) float64 { return math.Floor(x + 0.5) }, // JavaScript's: .5 goes up
	"sign": func(x float64) float64 {
		switch {
		case x > 0:
			return 1
		case x < 0:
			return -1
		}
		return x
	},
}

var jsMathConst = map[string]float64{
	"PI": math.Pi, "E": math.E, "LN2": math.Ln2, "LN10": math.Ln10,
	"LOG2E": math.Log2E, "LOG10E": math.Log10E, "SQRT2": math.Sqrt2, "SQRT1_2": 1 / math.Sqrt2,
}

// primary: number | '(' expr ')' | Math.NAME | Math.NAME '(' args ')'
func (p *jsParser) primary() (float64, error) {
	p.space()
	if p.eat("(") {
		v, err := p.expr()
		if err != nil || !p.eat(")") {
			return 0, errNotArithmetic
		}
		return v, nil
	}
	if p.eat("Math.") {
		start := p.pos
		for p.pos < len(p.src) && (isLetter(p.src[p.pos]) || p.src[p.pos] == '_' || (p.pos > start && isDigit(p.src[p.pos]))) {
			p.pos++
		}
		name := p.src[start:p.pos]
		if !p.eat("(") {
			if c, ok := jsMathConst[name]; ok {
				return c, nil
			}
			return 0, errNotArithmetic
		}
		var args []float64
		if !p.eat(")") {
			for {
				v, err := p.expr()
				if err != nil {
					return 0, err
				}
				args = append(args, v)
				if p.eat(")") {
					break
				}
				if !p.eat(",") {
					return 0, errNotArithmetic
				}
			}
		}
		return jsCall(name, args)
	}
	start := p.pos
	for p.pos < len(p.src) && (isDigit(p.src[p.pos]) || p.src[p.pos] == '.') {
		p.pos++
	}
	if p.pos < len(p.src) && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') && p.pos > start {
		q := p.pos + 1
		if q < len(p.src) && (p.src[q] == '+' || p.src[q] == '-') {
			q++
		}
		if q < len(p.src) && isDigit(p.src[q]) {
			for q < len(p.src) && isDigit(p.src[q]) {
				q++
			}
			p.pos = q
		}
	}
	if p.pos == start {
		return 0, errNotArithmetic
	}
	return strconv.ParseFloat(p.src[start:p.pos], 64)
}

func jsCall(name string, args []float64) (float64, error) {
	if f, ok := jsMath1[name]; ok && len(args) >= 1 {
		return f(args[0]), nil
	}
	switch name {
	case "pow":
		if len(args) >= 2 {
			return math.Pow(args[0], args[1]), nil
		}
	case "atan2":
		if len(args) >= 2 {
			return math.Atan2(args[0], args[1]), nil
		}
	case "random":
		return rand.Float64(), nil
	case "min", "max", "hypot":
		v := math.Inf(1)
		switch name {
		case "max":
			v = math.Inf(-1)
		case "hypot":
			v = 0
		}
		for _, a := range args {
			switch name {
			case "min":
				v = math.Min(v, a)
			case "max":
				v = math.Max(v, a)
			default:
				v = math.Hypot(v, a)
			}
		}
		return v, nil
	}
	return 0, errNotArithmetic
}

func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
