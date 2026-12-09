package rubyvm

import (
	"strings"
	"testing"
)

// The iterators written in Ruby (iter.rb) do what Ruby's own do: each is
// run against the one it stands in for (__unrefined calls Ruby's own), over
// arrays, hashes and ranges of several shapes, with and without a block,
// and leaving early.
func TestRubyIteratorsMatchRubysOwn(t *testing.T) {
	v := vm(t)
	_, other := run(t, v, `
bad = []
same = lambda do |what, a, b|
  bad << "#{what}: #{a.inspect} != #{b.inspect}" unless a == b
end
arrays = [[], [1], [3, 1, 2], [[1, 2], [3, 4]], [nil, false, :a, "s", 2.5], (1..9).to_a]
arrays.each do |a|
  r = []; c = []
  same.call("each ret", a.each { |x| r << x }, __unrefined(a, :each) { |x| c << x }); same.call("each", r, c)
  r = []; c = []
  a.each_with_index { |x, i| r << [x, i] }; __unrefined(a, :each_with_index) { |x, i| c << [x, i] }; same.call("each_with_index", r, c)
  r = []; c = []
  a.each_index { |i| r << i }; __unrefined(a, :each_index) { |i| c << i }; same.call("each_index", r, c)
  r = []; c = []
  a.reverse_each { |x| r << x }; __unrefined(a, :reverse_each) { |x| c << x }; same.call("reverse_each", r, c)
  same.call("map", a.map { |x| [x] }, __unrefined(a, :map) { |x| [x] })
  same.call("flat_map", a.flat_map { |x| [x, x] }, __unrefined(a, :flat_map) { |x| [x, x] })
  same.call("flat_map scalar", a.flat_map { |x| x }, __unrefined(a, :flat_map) { |x| x })
  same.call("select", a.select { |x| x }, __unrefined(a, :select) { |x| x })
  same.call("reject", a.reject { |x| x }, __unrefined(a, :reject) { |x| x })
  [2, 7].each do |n|
    r = []; c = []
    a.each_slice(n) { |s| r << s }; __unrefined(a, :each_slice, n) { |s| c << s }; same.call("each_slice #{n}", r, c)
    r = []; c = []
    a.each_cons(n) { |s| r << s }; __unrefined(a, :each_cons, n) { |s| c << s }; same.call("each_cons #{n}", r, c)
  end
  same.call("each_with_object", a.each_with_object([]) { |x, m| m << x }, __unrefined(a, :each_with_object, []) { |x, m| m << x })
  r = []; c = []
  a.cycle(2) { |x| r << x }; __unrefined(a, :cycle, 2) { |x| c << x }; same.call("cycle", r, c)
  # what the two-argument blocks are given
  r = []; c = []
  a.each { |x, y| r << [x, y] }; __unrefined(a, :each) { |x, y| c << [x, y] }; same.call("each |x, y|", r, c)
  r = []; c = []
  a.map { |x, y| r << [x, y] }; __unrefined(a, :map) { |x, y| c << [x, y] }; same.call("map |x, y|", r, c)
  # without a block: an enumerator over the same things
  same.call("each enum", a.each.to_a, __unrefined(a, :each).to_a)
  same.call("each_with_index enum", a.each_with_index.to_a, __unrefined(a, :each_with_index).to_a)
  same.call("map enum", a.map.with_index { |x, i| [i, x] }, __unrefined(a, :map).with_index { |x, i| [i, x] })
  same.call("each_slice enum", a.each_slice(2).to_a, __unrefined(a, :each_slice, 2).to_a)
  # leaving early
  same.call("break", a.each { |x| break x }, __unrefined(a, :each) { |x| break x })
  same.call("find", a.find { |x| x == 1 }, __unrefined(a, :each) { |x| break x if x == 1 }.then { |f| f.equal?(a) ? nil : f })
  same.call("find none", [1, 2].find { |x| x == 9 }, nil)
  same.call("find pairs", [[1, 2], [3, 4]].find { |p, q| q == 4 }, [3, 4])
end
grown = [1, 2, 3]; seen = []
grown.each { |x| seen << x; grown << 9 if grown.size < 5 }
same.call("each over an array that grows", seen, [1, 2, 3, 9, 9])

hashes = [{}, {a: 1}, {a: 1, "b" => [2], 3 => nil}]
hashes.each do |h|
  r = []; c = []
  same.call("hash each ret", h.each { |k, v| r << [k, v] }, __unrefined(h, :each) { |k, v| c << [k, v] }); same.call("hash each", r, c)
  r = []; c = []
  h.each { |pair| r << pair }; __unrefined(h, :each) { |pair| c << pair }; same.call("hash each |pair|", r, c)
  r = []; c = []
  h.each_pair { |k, v| r << [k, v] }; __unrefined(h, :each) { |k, v| c << [k, v] }; same.call("each_pair", r, c)
  r = []; c = []
  h.each_key { |k| r << k }; __unrefined(h, :each_key) { |k| c << k }; same.call("each_key", r, c)
  r = []; c = []
  h.each_value { |x| r << x }; __unrefined(h, :each_value) { |x| c << x }; same.call("each_value", r, c)
  same.call("hash map", h.map { |k, v| [k, v] }, h.to_a)
  same.call("hash find", h.find { |k, v| v == 1 }, __unrefined(h.to_a, :each) { |p| break p if p[1] == 1 }.then { |f| f.is_a?(Array) && f.size == 2 && !f[0].is_a?(Array) ? f : nil })
  same.call("hash first", h.first, h.to_a[0])
  same.call("hash first 2", h.first(2), h.to_a[0, 2])
  same.call("hash all?", h.all? { |k, v| v }, h.to_a.all? { |p| p[1] })
  same.call("hash none?", h.none? { |k, v| v.nil? }, h.to_a.none? { |p| p[1].nil? })
  same.call("hash each enum", h.each.to_a, h.to_a)
  same.call("hash each_with_index", h.each_with_index.to_a, h.to_a.each_with_index.to_a)
  same.call("hash sort_by", h.sort_by { |k, v| k.to_s }, h.to_a.sort_by { |p| p[0].to_s })
  same.call("hash min_by", h.min_by { |k, v| k.to_s }, h.to_a.min_by { |p| p[0].to_s })
end

ranges = [(1..4), (1...4), (3..1), (0..0), (-2..2), (1..), ("a".."d"), (1.0..2.0)]
ranges.each do |g|
  if g.end.nil?
    r = []; g.each { |x| r << x; break if x >= 3 }; same.call("endless each", r, [1, 2, 3])
    same.call("endless first", g.first(2), [1, 2])
    next
  end
  if g.begin.is_a?(Float)
    same.call("float range each", (g.each { } rescue :type_error), :type_error)
    next
  end
  r = []; c = []
  same.call("range each ret", g.each { |x| r << x }, __unrefined(g, :each) { |x| c << x }); same.call("range each #{g}", r, c)
  same.call("range map #{g}", g.map { |x| x }, c)
  same.call("range to_a #{g}", g.to_a, c)
  same.call("range first #{g}", g.first(2), c[0, 2])
  same.call("range find #{g}", g.find { |x| x == c[1] }, c[1])
  same.call("range include #{g}", g.include?(c[0]), !c.empty?) unless c.empty?
  same.call("range each_slice #{g}", g.each_slice(2).to_a, c.each_slice(2).to_a)
  same.call("range enum #{g}", g.each.to_a, c)
end

[[1, 4], [4, 1], [2, 2]].each do |a, b|
  r = []; c = []
  same.call("upto ret", a.upto(b) { |i| r << i }, __unrefined(a, :upto, b) { |i| c << i }); same.call("upto", r, c)
  r = []; c = []
  same.call("downto ret", a.downto(b) { |i| r << i }, __unrefined(a, :downto, b) { |i| c << i }); same.call("downto", r, c)
  [1, 2, -1].each do |by|
    r = []; c = []
    a.step(b, by) { |i| r << i }; __unrefined(a, :step, b, by) { |i| c << i }; same.call("step #{a} #{b} #{by}", r, c)
  end
end
same.call("upto enum", 1.upto(3).to_a, [1, 2, 3])
same.call("step by:", 1.step(by: 2, to: 7).to_a, [1, 3, 5, 7])
r = []; 1.0.step(2.0, 0.5) { |x| r << x }; same.call("float step", r, [1.0, 1.5, 2.0])
same.call("ring map", (ring 1, 2, 3).map { |x| x * 2 }, [2, 4, 6])
same.call("ring each_with_index", (ring 5, 6).each_with_index.to_a, [[5, 0], [6, 1]])
same.call("ring find", (ring 5, 6).find { |x| x > 5 }, 6)
same.call("any? pattern", [1, "a"].any?(String), true)
same.call("take_while", {a: 1, b: 2}.take_while { |k, v| v < 2 }, [[:a, 1]])
puts(bad.empty? ? "iterators ok" : "MISMATCH " + bad.first(6).join(" ;; "))
`, 1)
	logs := strings.Join(flat(other), " | ")
	if !strings.Contains(logs, "iterators ok") {
		t.Errorf("%s", logs)
	}
}
