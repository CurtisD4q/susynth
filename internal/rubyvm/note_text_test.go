package rubyvm

import (
	"strings"
	"testing"
)

// __kv, __send and __send_ev write a note's line faster than __send and the
// old option text did, and must write what they did: checked here against the old code, inside Ruby, on what
// the golden files do not hold (-0.0, NaN, infinities, the same Float
// again, tabs and newlines in fields, rings, string keys).
func TestNoteTextIsAsItWas(t *testing.T) {
	v := vm(t)
	code := `
old_kv = ->(h) { h.map { |k, v| "#{k}=#{v.is_a?(Float) ? v.round(5) : v}" }.join(",") }
old_send = ->(*f) { f.map { |x| x.to_s.tr("\t\n", "  ") }.join("\t") + "\n" }
bad = []
[
  { n: 60.0, amp: 1.0, pan: 0.0, r: 1.0, id: 5 },
  { pan: -0.0, a: 0.0, b: -0.0 },
  { x: 1.0 / 3, y: 1.0 / 3, z: 2.0 / 3 },
  { big: 1e20, tiny: 1e-9, neg: -12.345678912 },
  { int: 3, str: "s", sym: :beep, nilv: nil, t: true },
  { "str_key" => 1.5, 7 => 2.5 },
  {},
].each { |h| bad << ["kv", h.inspect] unless __kv(h) == old_kv.(h) }
[Float::NAN, Float::INFINITY, -Float::INFINITY].each do |f|
  a = (__kv({ v: f }) rescue $!.class)
  b = (old_kv.({ v: f }) rescue $!.class)
  bad << ["kv", f.inspect, a, b] unless a == b
end
[
  ["ev", "1.000000", "main", 3, "p", :beep, "n=60.0", 1],
  ["log", "a\ttab", "warn"],
  ["log", "two\nlines"],
  ["log", "both\t\n"],
  ["log", (ring 1, 2, 3), [1, [2, 3]], nil, true, 1.5],
  ["x"],
  [],
].each do |f|
  keep = $__out
  $__out = +""
  __send(*f)
  got = $__out
  $__out = keep
  bad << ["send", f.inspect, got, old_send.(*f)] unless got == old_send.(*f)
end
[
  ["1.000000", "main", 3, "p", :beep, "n=60.0,amp=1.0", 1],
  ["1.000000", "a\tb", 3, "s", "kick\tdrum", "x=1", 2],
  ["1.000000", "main", 0, "p", :saw, "note=a\nb", 1],
  ["1.000000", "old/x", 12, "f", (ring 1, 2), [1, [2, 3]], nil],
  ["0.500000", :sym, 1.5, true, "compressor\x1fkick", "", 0],
].each do |f|
  keep = $__out
  $__out = +""
  __send_ev(*f)
  got = $__out
  $__out = keep
  bad << ["send_ev", f.inspect, got, old_send.("ev", *f)] unless got == old_send.("ev", *f)
end
__send("log", bad.empty? ? "same" : bad.inspect)
`
	_, other := run(t, v, code, 0.01)
	found := false
	for _, m := range other {
		if m.Kind() == "log" {
			found = true
			if m.Arg(0) != "same" {
				t.Errorf("differs: %s", strings.Join(m, " "))
			}
		}
		if m.Kind() == "err" {
			t.Fatal(strings.Join(m, " "))
		}
	}
	if !found {
		t.Fatal("the check said nothing")
	}
}
