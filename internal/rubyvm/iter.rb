# Ruby's iterators, written in Ruby.
#
# In WebAssembly (ruby.wasm 2.7.1), leaving a block early leaves 24 KB of
# memory behind for good when the block was called by one of Ruby's
# iterators written in C: a break, a return, an exception, and above all a
# live_loop replaced while it sleeps inside one (it is ended by an
# exception, where it sleeps). `[60, 64, 67].each { |n| play n; sleep 0.5 }`
# is how Sonic Pi code is written, so every run of the code again left
# 24 KB for each such loop, and a break inside each left 24 KB every time
# it was reached. Ruby's memory in WebAssembly only grows.
#
# Each loop is on one line on purpose: while a thread runs, susynth counts
# the lines Ruby runs (the guard against a loop that never sleeps), and a
# loop over several lines here cost a third more of Ruby's time overall.
#
# An iterator written in Ruby leaves nothing (Integer#times and loop
# already are, in Ruby 3.4). So the ones that music code sleeps and breaks
# inside are written here: Array's, Hash's, Range's over whole numbers,
# and upto, downto and step. Each does what Ruby's own does, and hands
# over to Ruby's own (super) where it is given no block, or values this
# does not cover.
#
# They are refinements, in use only in the code a set is made of (the
# buffer, run_code, the libraries it requires, a ring's own iterators):
# susynth's runtime keeps Ruby's own, which are faster and which it never
# leaves early. Other iterators (an Enumerator's with_index, each_slice on
# something that is not an Array) are Ruby's own everywhere.

# The searches that stop early (find, first, all? …) are Enumerable's, in
# C, and stop by leaving the block each was given: over an each written in
# Ruby, as those below are, that too would leave memory behind. So for the
# classes whose each is in Ruby they are written in Ruby as well.
module RubyEachSearch
  def find(ifnone = nil)
    return to_enum(:find, ifnone) unless block_given?
    each { |*a| v = a.size > 1 ? a : a[0]; return v if yield(v) }
    ifnone&.call
  end
  def detect(ifnone = nil, &b) = find(ifnone, &b)

  def find_index(*want)
    return to_enum(:find_index) if want.empty? && !block_given?
    i = 0
    each { |*a| v = a.size > 1 ? a : a[0]; return i if want.empty? ? yield(v) : v == want[0]; i += 1 }
    nil
  end

  def first(*n)
    if n.empty?
      each { |*a| return a.size > 1 ? a : a[0] }
      return nil
    end
    take(n[0])
  end

  def take(n)
    n = Integer(n)
    raise ArgumentError, "attempt to take negative size" if n.negative?
    out = []
    return out if n.zero?
    each { |*a| out << (a.size > 1 ? a : a[0]); return out if out.size >= n }
    out
  end

  def take_while
    return to_enum(:take_while) unless block_given?
    out = []
    each { |*a| v = a.size > 1 ? a : a[0]; return out unless yield(v); out << v }
    out
  end

  def any?(*pat)
    each { |*a| v = a.size > 1 ? a : a[0]; return true if pat.empty? ? (block_given? ? yield(v) : v) : pat[0] === v }
    false
  end

  def all?(*pat)
    each { |*a| v = a.size > 1 ? a : a[0]; return false unless pat.empty? ? (block_given? ? yield(v) : v) : pat[0] === v }
    true
  end

  def none?(*pat)
    each { |*a| v = a.size > 1 ? a : a[0]; return false if pat.empty? ? (block_given? ? yield(v) : v) : pat[0] === v }
    true
  end

  def one?(*pat)
    n = 0
    each do |*a|
      v = a.size > 1 ? a : a[0]
      if pat.empty? ? (block_given? ? yield(v) : v) : pat[0] === v
        n += 1
        return false if n > 1
      end
    end
    n == 1
  end

  def include?(want)
    each { |*a| return true if (a.size > 1 ? a : a[0]) == want }
    false
  end
  def member?(want) = include?(want)
end


module SusynthIter
  refine Array do
    def each
      return super() unless block_given?
      i = 0; (yield self[i]; i += 1) while i < size; self
  end

    def each_with_index(*a)
      return super(*a) unless block_given? && a.empty?
      i = 0
      (yield self[i], i; i += 1) while i < size
      self
  end

    def each_index
      return super() unless block_given?
      i = 0
      (yield i; i += 1) while i < size
      self
  end

    def reverse_each
      return super() unless block_given?
      i = size - 1
      # (it may be made shorter meanwhile)
      ((i = size - 1) if i >= size; break if i < 0; yield self[i]; i -= 1) while i >= 0
      self
  end

    def map
      return super() unless block_given?
      out = []; i = 0; (out << yield(self[i]); i += 1) while i < size; out
  end
    alias collect map

    def flat_map
      return super() unless block_given?
      out = []
      i = 0
      (v = yield(self[i]); a = v.respond_to?(:to_ary) ? v.to_ary : nil; a ? out.concat(a) : out << v; i += 1) while i < size
      out
  end
    alias collect_concat flat_map

    def select
      return super() unless block_given?
      out = []
      i = 0
      (v = self[i]; out << v if yield(v); i += 1) while i < size
      out
  end
    alias filter select

    def reject
      return super() unless block_given?
      out = []
      i = 0
      (v = self[i]; out << v unless yield(v); i += 1) while i < size
      out
  end

    def each_slice(n)
      return super(n) unless block_given?
      raise ArgumentError, "invalid slice size" unless n.is_a?(Integer) && n.positive?
      i = 0
      (yield self[i, n]; i += n) while i < size
      self
  end

    def each_cons(n)
      return super(n) unless block_given?
      raise ArgumentError, "invalid size" unless n.is_a?(Integer) && n.positive?
      i = 0
      (yield self[i, n]; i += 1) while i + n <= size
      self
  end

    def each_with_object(memo)
      return super(memo) unless block_given?
      i = 0
      (yield self[i], memo; i += 1) while i < size
      memo
  end

    def cycle(n = nil)
      return super(n) unless block_given?
      if n.nil?
        until empty?
          i = 0
          (yield self[i]; i += 1) while i < size
        end
      else
        n = Integer(n)
        while n.positive?
          i = 0
          while i < size
            yield self[i]
            i += 1
          end
          n -= 1
        end
      end
      nil
  end
  end

  refine Hash do
    # Over the keys as they were when it began: a key taken out meanwhile is
    # passed over. (Ruby's own refuses a key added meanwhile; here it is
    # only not visited.)
    def each
      return super() unless block_given?
      ks = keys; i = 0; (k = ks[i]; (yield [k, self[k]] if key?(k)); i += 1) while i < ks.size; self
  end
    alias each_pair each

    def each_key
      return super() unless block_given?
      ks = keys
      i = 0
      (yield ks[i] if key?(ks[i]); i += 1) while i < ks.size
      self
  end

    def each_value
      return super() unless block_given?
      ks = keys
      i = 0
      (yield self[ks[i]] if key?(ks[i]); i += 1) while i < ks.size
      self
  end
  end

  refine Range do
    def each(&blk)
      a, b = self.begin, self.end
      return super(&blk) unless blk && a.is_a?(Integer) && (b.nil? || b.is_a?(Integer) || (b.is_a?(Float) && b.infinite?))
      i = a
      if b.nil? || b.is_a?(Float)
        return self if b.is_a?(Float) && b.negative?
        loop do
          yield i
          i += 1
        end
      end
      last = exclude_end? ? b - 1 : b
      (yield i; i += 1) while i <= last
      self
  end
  end

  refine Integer do
    def upto(to, &blk)
      return super(to, &blk) unless blk && to.is_a?(Integer)
      i = self
      (yield i; i += 1) while i <= to
      self
  end

    def downto(to, &blk)
      return super(to, &blk) unless blk && to.is_a?(Integer)
      i = self
      (yield i; i -= 1) while i >= to
      self
  end
  end

  refine Numeric do
    # The plain form, 1.step(9, 2) with whole numbers, in Ruby; by:, to:,
    # floats and the rest are Ruby's own.
    def step(*a, **kw, &blk)
      unless blk && kw.empty? && is_a?(Integer) && a.size.between?(1, 2) && a.all?(Integer) && a[1] != 0
        return super(*a, **kw, &blk)
      end
      to, by = a[0], a[1] || 1
      i = self
      if by.positive?
        (yield i; i += by) while i <= to
      else
        (yield i; i += by) while i >= to
      end
      self
  end
  end

  refine Array do
    import_methods RubyEachSearch
  end

  refine Hash do
    import_methods RubyEachSearch
  end

  refine Range do
    import_methods RubyEachSearch

    # first(n) is Range's own, in C, over each
    def first(*n)
      return super unless self.begin.is_a?(Integer) && !n.empty?
      take(n[0])
    end
  end
end
