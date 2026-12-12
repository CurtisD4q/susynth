# susynth-sonicpi's Sonic Pi runtime. It runs inside the WebAssembly Ruby sandbox and
# talks to the Go side over stdin/stdout, one tab-separated line per message.
#
# Go -> Ruby                         Ruby -> Go
#   run  id first last at mode nbytes  ran  id first last   (code accepted)
#        + code (mode: swap or pass)
#   kill name                          cue  name
#   chk  nbytes + code                 err  line thread message
#   adv  t                             ev   t thread line kind name k=v,... run
#   stop                               log  text
#   deck (mix in: the playing loops    bpm  value t
#        become the old set)           thr+ / thr- name kind
#   stopold                            ren  name newname
#   syn  names / smp names             .    (end of reply)
#
# Changing a live_loop that is playing (mode swap) starts a new version of it
# from the beginning of the pass the old one is in. The new version runs
# silently until the moment the change was asked for (the next beat or bar),
# then takes over, so it is heard in place, in time. If it fails before that
# moment the old version simply keeps playing; if it fails later, the last
# version that worked comes back, in time. Mode pass is Sonic Pi's way: the
# new code starts on the loop's next pass.
#
# Mixing in a set keeps the loops that are playing as the old set. Their
# names, cues and syncs are kept apart from the new set's, so both can have
# a :drums; the old set's tracks are called old/drums.
#
# Time is in seconds of the engine's sample clock. Every live_loop, in_thread
# and run is a Fiber with its own virtual time; sleep moves that time forward
# and hands control back to the scheduler, which always resumes the thread that
# is furthest behind. Nothing here ever waits on a real clock.

$stdout.binmode
$__out = +""
$__synths = []
$__synthset = {} # $__synths, to look up
$__samples = []
$__sampleset = {} # $__samples, to look up
$__sdur = {}
$__warned = {}
$__store = {}
$__caps = []
# The version of the line protocol with the Go side; vm.go checks it.
$__protocol = 1

# A field with a tab or a newline in it has them as spaces, so it stays one
# field on one line. A note's line is sent on every note, so its fields'
# text is joined in one go, and each is looked at only when one holds a tab
# or a newline (the line has more tabs than fields, or a newline).
def __send(*f)
  t = f.map(&:to_s)
  line = t.join("\t")
  line = t.map { |x| x.tr("\t\n", "  ") }.join("\t") if line.count("\t") != f.size - 1 || line.include?("\n")
  $__out << line << "\n"
end

# __send_ev sends a sound's line ("ev"): what __send does with these eight
# fields, in one string. Interpolating takes each field's to_s, as __send
# does; a field with a tab or a newline goes the long way (__send).
def __send_ev(time, tname, line, kind, name, kv, run)
  t = "ev\t#{time}\t#{tname}\t#{line}\t#{kind}\t#{name}\t#{kv}\t#{run}"
  if t.count("\t") == 7 && !t.include?("\n")
    $__out << t << "\n"
  else
    __send("ev", time, tname, line, kind, name, kv, run)
  end
end

# __kv writes a sound's options as k=v,k=v: a Float to 5 places. Formatting
# a Float is the costly part, and a set plays the same few values over and
# over, so their text is kept (not 0.0, which -0.0 would find, nor what is
# not finite).
$__ftext = {}
$__ktext = {} # "amp=" for :amp
$__kctext = {} # ",amp=" for :amp
def __kv(h)
  s = +""
  first = true
  h.each do |k, v|
    if first
      s << ($__ktext[k] ||= "#{k}=".freeze)
      first = false
    else
      s << ($__kctext[k] ||= ",#{k}=".freeze)
    end
    if v.is_a?(Float)
      if (t = $__ftext[v])
        s << t
      elsif v != 0.0 && v.finite?
        $__ftext.clear if $__ftext.size >= 4096
        s << ($__ftext[v] = v.round(5).to_s.freeze)
      else
        s << v.round(5).to_s
      end
    else
      s << (v.is_a?(String) ? v : "#{v}")
    end
  end
  s
end

def __flush
  $__out << ".\n"
  $stdout.write($__out)
  $stdout.flush
  $__out = +""
end

# Whether this machine can do something optional (live audio in, plug-ins),
# as the Go side said with "cap". Nothing uses it yet.
def __cap?(name)
  $__caps.include?(name.to_s)
end

def __warn_once(key, msg)
  return if $__warned[key]
  $__warned[key] = true
  __send("log", msg, "warn")
end

# ---- threads and the scheduler ------------------------------------------------

class SusynthStop < Exception; end

# SusynthNoSleep is raised in a thread that runs on without sleeping, to
# abandon it (the guard below). It was a throw, to a catch around every
# thread: but in WebAssembly an exception that passes over a catch on its
# way out leaves that catch's 23 KB of memory behind for good, and every
# loop a run of the code replaces is ended by one (__end_fiber). That was
# 23 KB for each loop of every run, for as long as susynth-sonicpi ran.
class SusynthNoSleep < Exception; end

# One of each is made, and raised again each time: an exception kept after
# it is rescued (ruby.wasm keeps some, backtrace and all, from stale words
# in memory it reads conservatively) is then at most these two.
$__stop_exc = SusynthStop.new
$__nosleep_exc = SusynthNoSleep.new

class SusynthThread
  attr_accessor :name, :kind, :time, :fiber, :ctx, :block, :next_block, :next_ctx,
                :slept, :alive, :wait_from, :wait_for, :seq, :cue_val, :start,
                :deck, :run_id, :next_run, :mute_until, :retire_at, :prev, :block_ctx,
                :good_block, :good_ctx, :good_run, :pass_start, :pass_ticks, :pass_rng,
                :pass_iter, :iteration
end

$__deck = 0      # the set being played; older numbers are the old set
$__swap = true   # mode swap (false: a changed loop starts on its next pass)
$__cue_hist = Hash.new { |h, k| h[k] = [] }

# __silent? is true while a new version of a loop catches up with the old one:
# it runs, but nothing it plays, cues or prints is sent.
def __silent?(th) = !th.nil? && !th.mute_until.nil? && th.time < th.mute_until - 1e-9

# __tname is the name the Go side knows a thread by.
def __tname(th) = th.deck == $__deck ? th.name.to_s : "old/#{th.name}"

$__run = []
$__waiting = Hash.new { |h, k| h[k] = [] }
$__loops = {}
$__seq = 0
$__cur = nil
$__cue_log = false
$__nosleep_hit = false
$__nosleep_line = 0
$__nosleep_left = 0
$__nosleep_n = 0
$__nosleep_t0 = 0.0

# A live_loop that never sleeps never yields its fiber, which used to wedge the
# whole sandbox. While a fiber is resumed, count what its own code does (not
# the runtime's) and abandon just that fiber if it runs on too long. Other
# loops keep their place in the scheduler.
#
# Code that runs is armed (__arm): each block, lambda and method body
# in it calls __btick, and each while/until/for pass __tick, so the count
# costs a call per pass. A run whose code could not be armed, or that
# evaluates strings of code, is traced instead: $__guard, a line trace,
# is enabled around each of its fibers' resumes. That is how every run was
# guarded before, and it was most of the time a step took when a loop woke:
# enabling and disabling a line trace rewrites every method Ruby has loaded,
# and every line Ruby runs while it is on calls the trace.
$__traced_runs = {}
$__guard_on = false # true while __step resumes a fiber, until the guard fires
$__guard = TracePoint.new(:line, :call, :b_call) do |tp|
  next if $__nosleep_hit || tp.path == "-e"
  $__nosleep_n += 1
  overdue = $__nosleep_n >= 4_000
  if !overdue && ($__nosleep_n & 15).zero?
    overdue = Process.clock_gettime(Process::CLOCK_MONOTONIC) - $__nosleep_t0 > 0.25
  end
  next unless overdue
  $__nosleep_hit = true
  $__nosleep_line = tp.lineno
  $__nosleep_n = 0
  tp.disable
  raise $__nosleep_exc
end

# __btick is planted at the start of every block, lambda and method body in
# armed code. A pass costs 4 of the budget: about what the line trace counted
# for a short block (the call, a line or two, the iterator's own lines), so a
# runaway loop is stopped after about as many passes as before.
def __btick
  return if !$__guard_on || $__nosleep_hit
  n = ($__nosleep_n += 4)
  overdue = n >= 4_000
  if !overdue && (n & 15).zero?
    overdue = Process.clock_gettime(Process::CLOCK_MONOTONIC) - $__nosleep_t0 > 0.25
  end
  return unless overdue
  $__nosleep_hit = true
  $__nosleep_line = __buffer_line(caller_locations(1, 12))
  $__nosleep_n = 0
  $__guard_on = false
  raise $__nosleep_exc
end

# An empty `while true; end` never changes line and never calls a method, so
# the trace above does not see it. __arm_spins plants one __tick per pass in
# while/until/for; __tick shares the same budget and abandons the fiber.
def __tick
  $__nosleep_n += 1
  overdue = $__nosleep_n >= 4_000
  if !overdue && ($__nosleep_n & 15).zero?
    overdue = Process.clock_gettime(Process::CLOCK_MONOTONIC) - $__nosleep_t0 > 0.25
  end
  return unless overdue
  $__nosleep_hit = true
  $__nosleep_line = __buffer_line(caller_locations(1, 12))
  $__nosleep_n = 0
  raise $__nosleep_exc
end

def __walk_spins(node, edits)
  return unless node.is_a?(RubyVM::AbstractSyntaxTree::Node)
  case node.type
  when :WHILE, :UNTIL
    __mark_spin(node, node.children[1], edits)
  when :FOR
    __mark_spin(node, node.children[2], edits)
  end
  node.children.each do |c|
    case c
    when RubyVM::AbstractSyntaxTree::Node then __walk_spins(c, edits)
    when Array then c.each { |x| __walk_spins(x, edits) }
    end
  end
end

def __mark_spin(node, _body, edits)
  edits << node.last_lineno
end

def __arm_spins(code)
  ast = __parse(code)
  edits = []
  __walk_spins(ast, edits)
  __tick_lines(code, edits)
rescue SyntaxError
  code
end

# __tick_lines plants __tick on the lines __walk_spins found.
def __tick_lines(code, edits)
  return code if edits.empty?
  lines = code.lines
  edits.uniq.each do |ln|
    i = ln - 1
    next if i.negative? || i >= lines.size || lines[i].include?("__tick")
    line = lines[i]
    if line.match?(/\bend\b/)
      # block form: the tick sits inside the body, on the end line, so an
      # empty `while true; end` still calls __tick every pass
      lines[i] = line.sub(/^(.*)\bend\b/, "\\1__tick; end")
    elsif (m = line.match(/\A(.*)\b(while|until)\b(.*)\z/))
      lines[i] = "(__tick; #{m[1].strip}) #{m[2]}#{m[3]}"
    end
  end
  lines.join
end

# __arm plants __btick at the start of every block, lambda and method body
# in code, on the line where the body starts, so line numbers stay as they
# are, and __tick in each while/until/for as __arm_spins does. It returns nil
# when code is not to be armed (it evaluates strings of code) or cannot be,
# and the run is traced instead; if Ruby will not take what it returns,
# __eval_armed falls back to tracing too.
#
# code is lines first..last of the buffer whose syntax tree is ast (from
# __parse, which __run has already made), or the whole of what ast is of
# when first is 1 and last is nil: one tree, walked once, for both kinds of
# tick.
def __arm(code, ast = nil, first = 1, last = nil)
  return nil if __trace?(code)
  ast ||= RubyVM::AbstractSyntaxTree.parse(code)
  last ||= first + code.count("\n")
  starts = [0]
  code.each_line { |l| starts << starts.last + l.bytesize }
  # offsets are counted from the start of code; lines from the buffer's
  # first line, so starts is indexed by line - first
  at = ->(line, col) { starts[line - first] + col }
  src = code.b
  ins = []
  spins = []
  __walk_arm(ast, src, at, first, last, ins, spins)
  out = src.dup
  # from the end, so each offset is still right when it is used
  ins.each_with_index.sort_by { |(o, _), i| [-o, -i] }.each { |(o, t), _| out.insert(o, t) }
  out.force_encoding(code.encoding)
  return nil unless out.valid_encoding?
  __tick_lines(out, spins.map { |ln| ln - first + 1 })
rescue SyntaxError, ArgumentError, NoMethodError, TypeError
  nil
end

# __walk_arm finds, in the nodes wholly on lines first..last, where to plant
# __btick (ins: [offset, text]) and the lines __walk_spins would give __tick.
def __walk_arm(node, src, at, first, last, ins, spins)
  return unless node.is_a?(RubyVM::AbstractSyntaxTree::Node)
  return if node.last_lineno < first || node.first_lineno > last
  inside = node.first_lineno >= first && node.last_lineno <= last
  if inside
    case node.type
    when :WHILE, :UNTIL, :FOR
      spins << node.last_lineno
    when :ITER, :LAMBDA
      scope = node.children.last
      __plant(node, scope, src, at, ins, false) if scope.is_a?(RubyVM::AbstractSyntaxTree::Node) && scope.type == :SCOPE
    when :DEFN, :DEFS
      scope = node.children.last
      __plant(node, scope, src, at, ins, true) if scope.is_a?(RubyVM::AbstractSyntaxTree::Node) && scope.type == :SCOPE
    end
  end
  node.children.each do |c|
    case c
    when RubyVM::AbstractSyntaxTree::Node then __walk_arm(c, src, at, first, last, ins, spins)
    when Array then c.each { |x| __walk_arm(x, src, at, first, last, ins, spins) }
    end
  end
end

# __plant arms one body: "__btick; " before its first statement, or before
# the closing `}` or `end` of an empty one. An endless method (def f = x)
# has no statements to stand before, so its body is wrapped: (__btick; x).
def __plant(node, scope, src, at, ins, method)
  body = scope.children[2]
  if body.nil?
    e = at.(node.last_lineno, node.last_column)
    if src.byteslice(e - 1, 1) == "}"
      ins << [e - 1, "__btick; "]
    elsif e >= 3 && src.byteslice(e - 3, 3) == "end"
      ins << [e - 3, "__btick; "]
    else
      raise ArgumentError, "no end to arm"
    end
    return
  end
  b = at.(body.first_lineno, body.first_column)
  before = src.byteslice([b - 64, 0].max, [b, 64].min).rstrip
  if method && before.end_with?("=") && !before.end_with?("==")
    ins << [b, "(__btick; "]
    ins << [at.(body.last_lineno, body.last_column), ")"]
  else
    ins << [b, "__btick; "]
  end
end

# __trace? says whether code evaluates strings of code: those are not armed,
# so its run is traced.
def __trace?(code) = code.match?(/\b(?:eval|instance_eval|class_eval|module_eval)\b/)

# __eval_armed evaluates armed code, or, with armed nil, plain code under
# the line trace. If Ruby will not take the armed code (a fault in __arm),
# it evaluates the plain code under the trace instead, and the rest of the
# run is traced too: nothing of it has run, since Ruby compiles all of the
# code before it runs any. Only that SyntaxError does this: one from
# compiling this very code (its path), raised where none of it is running.
# Code that runs and compiles other code (run_code) and fails is an error
# in the code, and is reported as one.
def __eval_armed(armed, plain, path, line, run_id)
  return __traced { TOPLEVEL_BINDING.eval(plain, path, line) } unless armed
  begin
    TOPLEVEL_BINDING.eval(armed, path, line)
  rescue SyntaxError => e
    raise unless e.path == path && (e.backtrace_locations || []).none? { |l| l.path == path }
    $__traced_runs[run_id.to_i] = true if run_id
    __traced { TOPLEVEL_BINDING.eval(__arm_spins(plain), path, line) }
  end
end

# __traced runs the block under the line trace, while a fiber runs (it is
# the guard's), unless the trace is on already: a traced run's resume has
# it on, and turning it off here would leave the rest of that resume
# unguarded.
def __traced
  return yield if !$__guard_on || $__guard.enabled?
  $__guard.enable
  begin
    yield
  ensure
    $__guard.disable
  end
end

# SPRng is Sonic Pi's random stream (SonicPi::Core::SPRand): every random
# number is read from a fixed table of 441000 values, at seed + index, so the
# same code makes the same choices as in Sonic Pi. Each thread has its own;
# nidx counts the threads it has started, which seeds them.
$__rstreams = {}
class SPRng
  attr_accessor :seed, :idx, :nidx, :src
  def initialize(seed = 0, idx = 0, nidx = 0, src = :white)
    @seed, @idx, @nidx, @src = seed, idx, nidx, src
  end

  def peek(max = 1, i = @idx, s = @seed)
    d = $__rstreams[@src] || $__rstreams[:white]
    return Random.rand * max unless d
    j = (((s + i) + 1) % 441000).to_i # scsynth swallows the first value
    v = d.getbyte(2 * j) | (d.getbyte(2 * j + 1) << 8)
    v -= 65536 if v >= 32768
    (v / 32768.0) * max
  end

  def rand!(max = 1)
    i = @idx
    @idx += 1
    peek(max, i)
  end

  def rand_i!(max) = rand!(max).to_i

  # child is the stream of a thread this one starts (in_thread, live_loop)
  def child(seed = nil)
    unless seed
      seed = peek(441000, @nidx)
      @nidx += 1
    end
    SPRng.new(seed + @seed, 0, @nidx, @src)
  end

  # shuffle as Sonic Pi does it: swaps read from a stream seeded from this one
  def shuffle(a)
    a = a.dup
    os, oi = @seed, @idx
    @seed, @idx = rand_i!(441000), 0
    n = a.size
    n.times do
      x, y = rand!(n).to_i, rand!(n).to_i
      a[x], a[y] = a[y], a[x]
    end
    @seed, @idx = os, oi + 1
    a
  end
end

def __default_ctx
  { bpm: 60.0, synth: :beep, sdef: {}, smpdef: {}, transpose: 0, octave: 0,
    rng: SPRng.new, ticks: {}, density: 1.0 }
end

$__main_ctx = __default_ctx

def __ctx
  $__cur ? $__cur.ctx : $__main_ctx
end

def __inherit(c, rng)
  { bpm: c[:bpm], link: c[:link], lpos: c[:lpos], synth: c[:synth], sfz: c[:sfz], plugin: c[:plugin], sends: c[:sends], sdef: c[:sdef].dup, smpdef: c[:smpdef].dup,
    transpose: c[:transpose], octave: c[:octave], rng: rng || SPRng.new, ticks: {}, density: 1.0,
    osc: c[:osc] }
end

def __buffer_line(locs)
  l = (locs || []).find { |x| x.path == "buffer" }
  l ? l.lineno : 0
end

def __report(e, th)
  line = __buffer_line(e.backtrace_locations)
  if line.zero? && th.block && (loc = th.block.source_location) && loc[0] == "buffer"
    line = loc[1]
  end
  msg = e.message.to_s.lines.first.to_s.strip
  msg = "#{e.class}: #{msg}" unless e.instance_of?(RuntimeError)
  if e.is_a?(NoMemoryError)
    # Ruby has a fixed amount of memory (vm.go's memoryLimit)
    msg = "Ruby's memory is full: this keeps more than it can hold (#{msg})"
  end
  where = th.kind == :loop ? "live_loop :#{th.name}: " : ""
  __send("err", line, __tname(th), where + msg)
end

def __spawn(kind, name, parent, at, ctx: nil, &body)
  th = SusynthThread.new
  th.name, th.kind, th.alive = name, kind, true
  th.time = at
  th.start = at
  th.seq = ($__seq += 1)
  th.deck = parent ? parent.deck : $__deck
  th.run_id = parent&.run_id
  th.mute_until = parent&.mute_until
  th.iteration = 0
  # a run starts at seed 0, as each run does in Sonic Pi; threads seed theirs
  # from their parent's stream
  pc = parent ? parent.ctx : $__main_ctx
  th.ctx = ctx || __inherit(pc, kind == :run ? SPRng.new : pc[:rng].child)
  th.fiber = Fiber.new do
    begin
      body.call(th)
    rescue SusynthStop
    rescue SusynthNoSleep
      line = $__nosleep_line.to_i
      $__nosleep_hit = false
      where = th.kind == :loop ? "live_loop :#{th.name}: " : ""
      __send("err", line, __tname(th), where + "did not sleep: add a sleep inside the loop")
      __loop_fallback(th) if th.kind == :loop
    rescue Exception => e
      __report(e, th)
    end
    :done
  end
  $__run << th
  __send("thr+", __tname(th), kind)
  th
end

def __finish(th)
  return unless th.alive
  th.alive = false
  $__run.delete(th)
  $__waiting.each_value { |list| list.delete(th) }
  key = [th.deck, th.name]
  $__loops.delete(key) if th.kind == :loop && $__loops[key].equal?(th)
  __send("thr-", __tname(th), th.kind)
  __end_fiber(th)
end

# __end_fiber ends a finished thread's fiber where it stopped (at a sleep or
# a sync), so its stack is given back. Left suspended, a fiber keeps its
# stack, and Ruby (in WebAssembly) reads every live stack for what it still
# holds, so a stack left behind can keep older loops alive in a chain: each
# run of the code left more of them, Ruby's memory grew without end, and
# susynth-sonicpi's collector took longer and longer, until notes came late.
def __end_fiber(th)
  f = th.fiber
  return unless f&.alive? && !f.equal?(Fiber.current)
  cur = $__cur
  $__cur = nil # nothing it does while it unwinds is played
  begin
    f.raise($__stop_exc)
  rescue FiberError, SusynthStop
    # a fiber that never started has no stack to give back
  ensure
    $__cur = cur
  end
end

def __nosleep_finish(th)
  return unless th && th.alive
  line = 0
  if th.block && (loc = th.block.source_location) && loc[0] == "buffer"
    line = loc[1]
  end
  where = th.kind == :loop ? "live_loop :#{th.name}: " : ""
  __send("err", line, __tname(th), where + "did not sleep: add a sleep inside the loop")
  __loop_fallback(th) if th.kind == :loop
  __finish(th)
end

def __step(th)
  # an old version of a loop stops where its new version takes over
  if th.retire_at && th.time >= th.retire_at - 1e-9
    __finish(th)
    return
  end
  $__cur = th
  $__nosleep_hit = false
  $__nosleep_n = 0
  $__nosleep_t0 = Process.clock_gettime(Process::CLOCK_MONOTONIC)
  traced = $__traced_runs.key?(th.run_id.to_i)
  $__guard_on = true
  $__guard.enable if traced
  begin
    r = th.fiber.resume
  ensure
    $__guard.disable if traced
    $__guard_on = false
    $__cur = nil
  end
  case r
  when :sleep
  when Array # [:sync, name]
    $__run.delete(th)
    th.wait_from = th.time
    $__waiting[r[1]] << th
  else
    __finish(th)
  end
end

def __advance(limit)
  steps = 0
  idle = 0
  $__waiting.values.flatten.each do |w|
    __finish(w) if w.alive && w.retire_at && w.retire_at < limit
  end
  loop do
    # at the same moment, a run goes first: a change timed for a beat must be
    # in place before anything plays on that beat
    th = $__run.min_by { |t| [t.time, t.kind == :run ? 0 : 1, t.seq] }
    break if th.nil? || th.time >= limit
    before = th.time
    catching_up = __silent?(th)
    __step(th)
    steps += 1 unless catching_up
    # sleep 0 yields, so the line guard never sees a long run, but virtual
    # time does not move and this loop would never reach `limit`.
    if th.alive && th.time <= before + 1e-9
      idle += 1
    else
      idle = 0
    end
    if th.alive && idle >= 48
      __nosleep_finish(th)
      idle = 0
    elsif steps >= 4_000
      stuck = $__run.min_by { |t| [t.time, t.kind == :run ? 0 : 1, t.seq] }
      __nosleep_finish(stuck) if stuck && stuck.time < limit
      steps = 0
    end
  end
end

def __kill_named(name)
  name = name.to_s.sub(/\A:/, "")
  list = ($__run + $__waiting.values.flatten).uniq.select { |th| th.alive && __tname(th) == name }
  if list.empty?
    __send("log", ":#{name} is not running")
    return
  end
  list.each { |th| __finish(th) }
end

def __stop_all
  $__main_ctx = __default_ctx
  ($__run + $__waiting.values.flatten).uniq.each { |th| __finish(th) }
  $__run.clear
  $__waiting.clear
  $__loops.clear
  $__last_cue.clear
  $__cue_hist.clear
  $__live_audio.clear
  $__buses.clear
  # the next run is sent the grid again; an old point left here would time
  # that run's first beats on a tempo that is no longer playing
  $__grid.clear
end

def __threads = ($__run + $__waiting.values.flatten).uniq.select(&:alive)

# __new_deck makes the loops that are playing the old set, ready for a set to
# be mixed in. An old set that is still there stops first.
def __new_deck
  __threads.each { |th| __finish(th) if th.deck < $__deck }
  names = __threads.map { |th| th.name.to_s }.uniq
  $__deck += 1
  names.each { |n| __send("ren", n, "old/#{n}") }
  $__main_ctx = __default_ctx
end

def __stop_old
  __threads.each { |th| __finish(th) if th.deck < $__deck }
end

# Settings made at the top level of a run (use_bpm, use_synth…) also become the
# defaults for later runs, so ^E on a single loop keeps the file's tempo even
# though the use_bpm line wasn't part of that block. A full run resets them.
def __top_set(key, val)
  __ctx[key] = val
  $__main_ctx[key] = val if $__cur && $__cur.kind == :run
  nil
end

def __need_thread(what)
  raise "#{what} only works inside running code" unless $__cur
  $__cur
end

# ---- timing -------------------------------------------------------------------

def sleep(beats)
  th = __need_thread("sleep")
  b = beats.is_a?(Numeric) ? beats.to_f : beats.to_s.to_f
  raise ArgumentError, "sleep needs a number of beats" if b.nan? || b.infinite?
  if th.ctx[:link] && b.positive?
    # in step with the shared grid: so many of its beats on from here
    __grid_move(th, __grid_pos(th) + b / th.ctx[:density])
  else
    th.time += b * 60.0 / th.ctx[:bpm] / th.ctx[:density]
  end
  # Sonic Pi lets time go backwards (a negative sleep) and a sleep inside
  # time_warp only moves that block's time: neither hands control back.
  return nil if b.negative? || th.ctx[:warp]
  th.slept = true
  Fiber.yield(:sleep)
  nil
end

def wait(beats) = sleep(beats)

$__last_cue = {}

def sync(*names, **_opts)
  th = __need_thread("sync")
  th.slept = true
  name = names.first.to_s.sub(/\A:/, "").to_sym
  key = [th.deck, name]
  if __pattern?(name)
    Fiber.yield([:sync, key])
    th.wait_for = [key, th.time]
    return th.cue_val
  end
  # a cue at exactly this moment counts, whichever thread the scheduler ran first
  if (c = $__last_cue[key]) && (c[0] - th.time).abs < 1e-9 && th.wait_for != [key, c[0]]
    th.wait_for = [key, c[0]]
    th.cue_val = c[1]
    return th.cue_val
  end
  # A version catching up starts in the past: the cues it would have waited
  # for have already happened, so it takes them from the history.
  if __silent?(th) && (c = $__cue_hist[key].find { |ct, _| ct >= th.time - 1e-9 && th.wait_for != [key, ct] })
    th.time = c[0]
    th.wait_for = [key, c[0]]
    th.cue_val = c[1]
    return th.cue_val
  end
  Fiber.yield([:sync, key])
  th.wait_for = [key, th.time]
  th.cue_val
end
alias sync_bpm sync

def __cue(name, val, log)
  th = $__cur
  return nil if __silent?(th)
  t = th ? th.time : 0.0
  name = name.to_s.sub(/\A:/, "").to_sym
  deck = th ? th.deck : $__deck
  key = [deck, name]
  $__last_cue[key] = [t, val]
  hist = $__cue_hist[key]
  hist << [t, val]
  hist.shift while hist.size > 256 || (hist.size > 1 && hist.first[0] < t - 120)
  list = $__waiting.delete(key) || []
  keep = []
  list.each do |w|
    if t >= w.wait_from && w.alive
      w.time = t
      w.cue_val = val
      $__run << w
    else
      keep << w
    end
  end
  $__waiting[key] = keep unless keep.empty?
  __send("cue", deck == $__deck ? name.to_s : "old/#{name}") if log
  nil
end

def cue(name, *args, **kw)
  val = kw.empty? ? (args.size <= 1 ? args.first : args) : kw
  __cue(name, val, true)
end

# stop ends this thread; stop :name ends the loop or thread called name.
def stop(name = nil)
  raise SusynthStop if name.nil?
  __kill_named(name)
  nil
end

def live_loop(name = nil, **opts, &blk)
  unless name.is_a?(Symbol) || name.is_a?(String)
    raise ArgumentError, "live_loop needs a name, like: live_loop :drums do"
  end
  raise ArgumentError, "live_loop :#{name} needs a do ... end block" unless blk
  name = name.to_sym
  $__section_loops << name if $__section_loops
  parent = __need_thread("live_loop")
  cur = $__loops[[parent.deck, name]]
  # Sonic Pi starts every live_loop with in_thread, which seeds the thread
  # from the parent's stream even when the loop is already running
  rng = parent.ctx[:rng].child
  rng.seed, rng.idx, rng.nidx = opts[:seed], 0, 0 if opts[:seed]
  if cur && cur.alive
    if !$__swap || cur.pass_start.nil?
      # Sonic Pi's way, and a loop still waiting for its first pass: the new
      # code starts on the next pass.
      cur.next_block, cur.next_ctx, cur.next_run = blk, parent.ctx, parent.run_id
      return nil
    end
    # The new version starts where the old one's pass started and is heard
    # from now (this run starts on the beat or bar the change waits for).
    cur.retire_at = parent.time
    __loop_version(name, blk, parent.ctx, parent, cur.pass_start, prev: cur, mute_until: parent.time)
    return nil
  end
  __loop_version(name, blk, parent.ctx, parent, parent.time, opts: opts, rng: rng)
  nil
end

# __loop_version starts a thread for a live_loop. With prev it continues
# prev's pass: the same ticks, random numbers and pass number.
def __loop_version(name, blk, pctx, parent, at, opts: {}, prev: nil, mute_until: nil, rng: nil)
  th = __loop_thread(name, parent, at, __inherit(pctx, rng), opts)
  th.block, th.block_ctx, th.mute_until, th.prev = blk, pctx, mute_until, prev
  if prev
    th.ctx[:ticks] = prev.pass_ticks.dup if prev.pass_ticks
    th.ctx[:rng] = prev.pass_rng.dup if prev.pass_rng
    th.iteration = prev.pass_iter || 0
    # what prev was playing until now is what to go back to if this fails
    th.good_block, th.good_ctx, th.good_run = prev.block, prev.block_ctx, prev.run_id
  end
  $__loops[[th.deck, name]] = th
  th
end

# __loop_thread starts the thread a live_loop runs on. The block is made
# here, not where the thread is set up, so it holds only what it uses: a
# block made in __loop_version would hold that method's prev, the version
# it took over from, and so every earlier version of the loop in a chain,
# each with its fiber and stack, for as long as the loop played.
def __loop_thread(name, parent, at, ctx, opts)
  __spawn(:loop, name, parent, at, ctx: ctx) { |me| __loop_body(me, opts) }
end

def __loop_body(me, opts)
  sync(opts[:sync]) if opts[:sync]
  sleep(opts[:delay]) if opts[:delay]
  loop do
    if me.next_block
      me.block, me.block_ctx = me.next_block, me.next_ctx
      me.run_id = me.next_run if me.next_run
      nc = __inherit(me.next_ctx, nil)
      nc[:rng], nc[:ticks] = me.ctx[:rng], me.ctx[:ticks]
      me.ctx = nc
      me.next_block = nil
    end
    me.pass_start = me.time
    me.pass_ticks = me.ctx[:ticks].dup
    me.pass_rng = me.ctx[:rng].dup
    me.pass_iter = me.iteration
    __cue(me.name, nil, $__cue_log)
    me.slept = false
    begin
      me.block.call(me.iteration)
      raise "did not sleep: add a sleep inside the loop" unless me.slept
    rescue SusynthStop, SusynthNoSleep
      raise
    rescue Exception => e
      __report(e, me)
      __loop_fallback(me)
      return
    end
    me.iteration += 1
    me.good_block, me.good_ctx, me.good_run = me.block, me.block_ctx, me.run_id
    # a pass has worked, so the version this one took over from is never
    # gone back to (__loop_fallback): let it go
    me.prev = nil
  end
end

# __loop_fallback keeps a loop playing when a new version of it fails: the old
# version carries on if it has not handed over yet, otherwise the last version
# that worked starts again from the failed pass's start and is heard from the
# moment of the error. A version that has worked before and now fails stops,
# as it always did: starting it again would fail again.
def __loop_fallback(me)
  key = [me.deck, me.name]
  return unless $__loops[key].equal?(me)
  pv = me.prev
  if __silent?(me) && pv&.alive
    pv.retire_at = nil
    $__loops[key] = pv
    __send("log", ":#{me.name} kept the old version")
    return
  end
  gb = me.good_block
  return if gb.nil? || gb.equal?(me.block) || me.pass_start.nil?
  at = me.pass_start
  fb = __loop_thread(me.name, me, at, __inherit(me.good_ctx, nil), {})
  fb.block, fb.block_ctx, fb.run_id = gb, me.good_ctx, me.good_run
  fb.mute_until = me.time
  fb.ctx[:ticks] = me.pass_ticks.dup
  fb.ctx[:rng] = me.pass_rng.dup
  fb.iteration = me.pass_iter
  fb.good_block, fb.good_ctx, fb.good_run = gb, me.good_ctx, me.good_run
  $__loops[key] = fb
  __send("log", ":#{me.name} went back to the version that worked")
end

# ---- arrangement ------------------------------------------------------------
# A song is sections played one after another, each so many bars long (four
# beats a bar). A section's block starts its live_loops; when the next
# section starts, the loops it does not start again are stopped, and the
# last section's loops stop when it ends (or the song goes round again with
# repeat: true). Each section cues its name, so other code can sync on it.
# This is susynth-sonicpi's own; Sonic Pi has no arrangement.
#
#   song do
#     section :intro, bars: 4 do
#       live_loop(:drums) { sample :bd_haus; sleep 1 }
#     end
#     section :verse, bars: 8 do
#       live_loop(:drums) { sample :bd_haus; sleep 1 }
#       live_loop(:bass) { play :e2; sleep 0.5 }
#     end
#   end
$__section_loops = nil
$__sections = nil

def section(name, bars: 4, &blk)
  raise ArgumentError, "section goes inside song do ... end" unless $__sections
  raise ArgumentError, "section :#{name} needs a do ... end block" unless blk
  raise ArgumentError, "section :#{name} needs bars: of at least 1" unless bars.to_f >= 1
  $__sections << [name.to_s.sub(/\A:/, "").to_sym, bars.to_f, blk]
  nil
end

# The song that is playing, for goto_section and the footer: its sections'
# names, the one playing, and a jump that has been asked for.
$__song = nil

def __song_tell
  s = $__song
  return __send("sec", "", "0", "", "", "0") unless s
  g = s[:goto]
  nxt = g ? s[:names][g[:index]] : (s[:hold] ? s[:current] : nil)
  __send("sec", s[:current].to_s, s[:bars].to_s, s[:names].join(","), nxt.to_s, (g ? g[:hold] : s[:hold]) ? "1" : "0")
end

# goto_section :chorus has the song that is playing go to that section when
# the one playing now ends, instead of the next in order. at: :bar goes at
# the next bar line; hold: true stays in the section, going round it, until
# another goto_section. :next, :previous and :again mean what they say
# (unless a section has that name). From the keys: Alt+j and Alt+J go to
# the next and previous section, Alt+g asks for a name, Alt+h holds.
def goto_section(name, at: :end, hold: false)
  s = $__song
  unless s && s[:thread].alive
    __warn_once("goto", "goto_section needs a song playing (song do ... end)")
    return nil
  end
  raise ArgumentError, "goto_section's at: is :end (when this section ends) or :bar (the next bar line), not #{at.inspect}" unless %i[end bar].include?(at.to_s.to_sym)
  n = name.to_s.sub(/\A:/, "").to_sym
  cur = s[:names].index(s[:current]) || 0
  i = s[:names].index(n)
  i ||= case n
        when :next then (cur + 1) % s[:names].size
        when :previous, :prev then (cur - 1) % s[:names].size
        when :again then cur
        end
  raise ArgumentError, "the song has no section :#{n}; it has #{s[:names].map(&:inspect).join(', ')}" unless i
  s[:goto] = { index: i, at: at.to_s.to_sym, hold: hold ? true : false }
  __song_tell
  nil
end

def song(name: :song, repeat: false, &blk)
  raise ArgumentError, "song needs a do ... end block with sections in it" unless blk
  outer = $__sections
  $__sections = []
  begin
    blk.call
    parts = $__sections
  ensure
    $__sections = outer
  end
  raise ArgumentError, "a song needs at least one section" if parts.empty?
  in_thread(name: name) do
    me = __need_thread("song")
    st = $__song = { names: parts.map(&:first), thread: me, hold: false, goto: nil }
    playing = []
    i = 0
    loop do
      sname, bars, sblk = parts[i]
      $__section_loops = []
      begin
        sblk.call
        started = $__section_loops
      ensure
        $__section_loops = nil
      end
      (playing - started).each { |l| __kill_named(l) }
      playing = started
      cue sname
      st[:current], st[:bars] = sname, bars
      __song_tell if $__song.equal?(st)
      __send("log", "section :#{sname} (#{bars.to_i == bars ? bars.to_i : bars} bars)")
      # a bar at a time, so a jump asked for at: :bar is taken at the next one
      done = 0.0
      while done < bars
        step = [1.0, bars - done].min
        sleep step * 4
        done += step
        break if st[:goto] && st[:goto][:at] == :bar
      end
      g, st[:goto] = st[:goto], nil
      if g
        i = g[:index]
        st[:hold] = g[:hold]
      elsif !st[:hold]
        i += 1
        if i >= parts.size
          break unless repeat
          i = 0
        end
      end
    end
    playing.each { |l| __kill_named(l) }
    if $__song.equal?(st)
      $__song = nil
      __song_tell
    end
  end
  nil
end

def in_thread(name: nil, delay: 0, sync: nil, seed: nil, **_opts, &blk)
  parent = __need_thread("in_thread")
  n = name ? name.to_sym : :thread
  rng = parent.ctx[:rng].child(seed) # before the name check, as in Sonic Pi
  return nil if name && $__run.any? { |t| t.name == n }
  __spawn(:thread, n, parent, parent.time, ctx: __inherit(parent.ctx, rng)) do
    sync(sync) if sync
    sleep(delay) if delay.to_f > 0
    blk.call
  end
  nil
end

def at(times = [0], values = nil, &blk)
  times = times.is_a?(Numeric) ? [times] : times.to_a
  vals = values&.to_a
  times.each_with_index do |t, i|
    in_thread do
      sleep(t)
      if blk.arity.zero? then blk.call
      elsif vals then blk.call(vals[i % vals.size], i)
      else blk.call(t, i)
      end
    end
  end
  nil
end

def density(d, &blk)
  raise ArgumentError, "density needs a do ... end block" unless blk
  raise ArgumentError, "density must be above 0" unless d.is_a?(Numeric) && d.positive?
  c = __ctx
  old = c[:density]
  c[:density] = old * d.to_f
  reps = d < 1 ? 1 : d.to_i
  reps.times { |i| blk.arity.zero? ? blk.call : blk.call(i) }
  nil
ensure
  c[:density] = old if c
end

# The grid is susynth-sonicpi's beat grid as Go keeps it: which beat falls at which
# moment, and the tempo from there. When susynth-sonicpi follows a Link session the
# grid is the session's, so code that keeps to it (use_bpm :link) plays in
# time with every other program in the session, tempo changes and all. Go
# sends a new piece of grid whenever it changes ("grid" below): each piece
# is [from this time, this beat falls then, tempo].
$__grid = []

def __grid_put(t0, b0, bpm)
  $__grid.reject! { |g| g[0] >= t0 }
  $__grid << [t0, b0, bpm]
  $__grid.shift while $__grid.size > 32
end

def __grid_at(t)
  seg = $__grid.first
  $__grid.each do |g|
    break if g[0] > t
    seg = g
  end
  seg || [0.0, 0.0, $__main_ctx[:bpm].is_a?(Numeric) ? $__main_ctx[:bpm] : 60.0]
end

def __grid_beat(t)
  g = __grid_at(t)
  g[1] + (t - g[0]) * g[2] / 60.0
end

def __grid_bpm(t) = __grid_at(t)[2]

# The time the grid reaches beat b, for a thread now at time from: through
# every piece of grid between here and there.
def __grid_time(b, from)
  segs = $__grid.empty? ? [__grid_at(from)] : $__grid
  idx = 0
  segs.each_with_index { |g, k| idx = k if g[0] <= from }
  t = from
  loop do
    g = segs[idx]
    t = g[0] + (b - g[1]) * 60.0 / g[2]
    nxt = segs[idx + 1]
    break unless nxt && t > nxt[0]
    idx += 1
  end
  [t, from].max
end

# A thread that keeps to the grid counts in beats, not seconds: it knows the
# beat it is on, and each sleep takes it to a later beat, wherever the grid
# then puts that beat. So when the tempo changes while it sleeps, or the
# session's beat is moved, its next note is back on the beat.
def __grid_pos(th)
  pos = th.ctx[:lpos]
  pos && (pos[0] - th.time).abs < 1e-9 ? pos[1] : __grid_beat(th.time)
end

def __grid_move(th, beat)
  th.time = __grid_time(beat, th.time)
  th.ctx[:lpos] = [th.time, beat]
  th.ctx[:bpm] = __grid_bpm(th.time)
end

def __link_on(c)
  __warn_once("nolink", "Link is off in Settings, so use_bpm :link keeps to susynth-sonicpi's own tempo") unless __cap?(:link)
  c[:link] = true
  c[:bpm] = __grid_bpm($__cur ? $__cur.time : 0.0)
end

# link waits for the session's next bar line (quantum beats long), as in
# Sonic Pi, and keeps this thread to the session's tempo from then on.
def link(quantum = 4, phase = 0, **_o)
  th = __need_thread("link")
  __link_on(th.ctx)
  q = quantum.to_f
  q = 4.0 unless q.positive?
  b = __grid_pos(th)
  __grid_move(th, ((b - phase.to_f) / q - 1e-9).ceil * q + phase.to_f)
  return nil if th.ctx[:warp]
  th.slept = true
  Fiber.yield(:sleep)
  nil
end

def link_sync(quantum = 4, phase = 0, **o) = link(quantum, phase, **o)

# set_link_bpm! changes the tempo for everyone in the Link session (or, with
# Link off, susynth-sonicpi's own tempo), from the time the code has reached.
def set_link_bpm!(bpm)
  raise ArgumentError, "set_link_bpm! needs a tempo, like set_link_bpm! 120" unless bpm.is_a?(Numeric) && bpm.positive?
  __send("lbpm", bpm.to_f, format("%.6f", $__cur ? $__cur.time : 0))
  nil
end

def use_bpm(b, &blk)
  raise ArgumentError, "use_bpm does not take a block, use with_bpm" if blk
  if b.to_s == "link"
    c = __ctx
    __link_on(c)
    if $__cur && $__cur.kind == :run
      $__main_ctx[:link] = true
      $__main_ctx[:bpm] = c[:bpm]
    end
    return nil
  end
  unless b.is_a?(Numeric) && b.positive?
    # a tempo read with get before anything set it
    __warn_once("bpm#{b.inspect}", "use_bpm #{b.inspect} isn't a tempo here; keeping #{__ctx[:bpm].round(2)} bpm")
    return nil
  end
  b = b.to_f
  __top_set(:link, false)
  __top_set(:bpm, b)
  __send("bpm", b, format("%.6f", $__cur ? $__cur.time : 0)) if $__cur.nil? || $__cur.kind == :run
  nil
end

def with_bpm(b, &blk)
  c = __ctx
  old, was = c[:bpm], c[:link]
  if b.to_s == "link"
    __link_on(c)
  elsif b.is_a?(Numeric) && b.positive?
    c[:bpm], c[:link] = b.to_f, false
  end
  blk.call
ensure
  c[:bpm], c[:link] = old, was if c
end

def current_bpm = __ctx[:bpm]
def vt = $__cur ? $__cur.time - $__cur.start : 0.0
def beat = vt * current_bpm / 60.0
def rt(t) = t.to_f * current_bpm / 60.0
def bt(t) = t.to_f * 60.0 / current_bpm

# ---- notes, chords, scales ------------------------------------------------------

NOTE_BASE = { "c" => 0, "d" => 2, "e" => 4, "f" => 5, "g" => 7, "a" => 9, "b" => 11 }.freeze

def note(n, octave: nil)
  case n
  when nil, :r, :rest, :R then nil
  when Numeric then n
  when Symbol, String
    s = n.to_s.downcase
    return nil if s == "r" || s == "rest"
    m = s.match(/\A([a-g])(s|b|#|f|n)?(-?\d+)?\z/)
    raise ArgumentError, "#{n.inspect} isn't a note (try :c4, :fs3, :eb2 or 60)" unless m
    v = NOTE_BASE[m[1]]
    v += 1 if m[2] == "s" || m[2] == "#"
    v -= 1 if m[2] == "b" || m[2] == "f"
    oct = m[3] ? m[3].to_i : (octave || 4)
    v + (oct + 1) * 12
  else
    raise ArgumentError, "#{n.inspect} isn't a note"
  end
end

def note_info(n) = note(n)
def midi_to_hz(n) = 440.0 * 2**((note(n) - 69) / 12.0)
def hz_to_midi(f) = 69 + 12 * Math.log2(f.to_f / 440.0)

# Sonic Pi's chords (app/server/ruby/lib/sonicpi/chord.rb), plus :power, :sus and :m7b9.
CHORDS = {
  "1" => [0], "5" => [0, 7], "+5" => [0, 4, 8], "m+5" => [0, 3, 8], "sus2" => [0, 2, 7],
  "sus4" => [0, 5, 7], "6" => [0, 4, 7, 9], "m6" => [0, 3, 7, 9], "7sus2" => [0, 2, 7, 10],
  "7sus4" => [0, 5, 7, 10], "7-5" => [0, 4, 6, 10], "halfdiminished" => [0, 3, 6, 10],
  "7+5" => [0, 4, 8, 10], "m7+5" => [0, 3, 8, 10], "9" => [0, 4, 7, 10, 14],
  "m9" => [0, 3, 7, 10, 14], "m7+9" => [0, 3, 7, 10, 14], "maj9" => [0, 4, 7, 11, 14],
  "9sus4" => [0, 5, 7, 10, 14], "9-5" => [0, 4, 6, 10, 14], "6*9" => [0, 4, 7, 9, 14],
  "m6*9" => [0, 3, 7, 9, 14], "7-9" => [0, 4, 7, 10, 13], "m7-9" => [0, 3, 7, 10, 13],
  "7-10" => [0, 4, 7, 10, 15], "7+9" => [0, 4, 7, 10, 15], "7-11" => [0, 4, 7, 10, 16],
  "7-13" => [0, 4, 7, 10, 20], "9+5" => [0, 4, 8, 10, 14], "m9+5" => [0, 3, 8, 10, 14],
  "7+5-9" => [0, 4, 8, 10, 13], "m7+5-9" => [0, 3, 8, 10, 13], "11" => [0, 4, 7, 10, 14, 17],
  "m11" => [0, 3, 7, 10, 14, 17], "maj11" => [0, 4, 7, 11, 14, 17], "11+" => [0, 4, 7, 10, 14, 18],
  "m11+" => [0, 3, 7, 10, 14, 18], "13" => [0, 4, 7, 10, 14, 17, 21],
  "m13" => [0, 3, 7, 10, 14, 17, 21], "maj13" => [0, 4, 7, 11, 14, 17, 21], "add2" => [0, 2, 4, 7],
  "add4" => [0, 4, 5, 7], "add9" => [0, 4, 7, 14], "add11" => [0, 4, 7, 17],
  "add13" => [0, 4, 7, 21], "madd2" => [0, 2, 3, 7], "madd4" => [0, 3, 5, 7],
  "madd9" => [0, 3, 7, 14], "madd11" => [0, 3, 7, 17], "madd13" => [0, 3, 7, 21],
  "major" => [0, 4, 7], "maj" => [0, 4, 7], "M" => [0, 4, 7], "minor" => [0, 3, 7],
  "min" => [0, 3, 7], "m" => [0, 3, 7], "major7" => [0, 4, 7, 11], "maj7" => [0, 4, 7, 11],
  "dom7" => [0, 4, 7, 10], "7" => [0, 4, 7, 10], "M7" => [0, 4, 7, 11], "minor7" => [0, 3, 7, 10],
  "min7" => [0, 3, 7, 10], "m7" => [0, 3, 7, 10], "minor_major7" => [0, 3, 7, 11],
  "mM7" => [0, 3, 7, 11], "mmaj7" => [0, 3, 7, 11], "augmented" => [0, 4, 8], "a" => [0, 4, 8],
  "diminished" => [0, 3, 6], "dim" => [0, 3, 6], "i" => [0, 3, 6], "diminished7" => [0, 3, 6, 9],
  "dim7" => [0, 3, 6, 9], "i7" => [0, 3, 6, 9], "halfdim" => [0, 3, 6, 10],
  "m7b5" => [0, 3, 6, 10], "m7-5" => [0, 3, 6, 10], "minor6" => [0, 3, 7, 9],
  "major6" => [0, 4, 7, 9], "minor9" => [0, 3, 7, 10, 14], "major9" => [0, 4, 7, 11, 14],
  "minor11" => [0, 3, 7, 10, 14, 17], "major11" => [0, 4, 7, 11, 14, 17],
  "minor13" => [0, 3, 7, 10, 14, 17, 21], "power" => [0, 7], "sus" => [0, 5, 7],
  "m7b9" => [0, 3, 7, 10, 13]
}.freeze

# Sonic Pi's scales (app/server/ruby/lib/sonicpi/scale.rb) as steps between notes, plus
# :natural_minor, :kumai and :gong_scale. The Turkish makams use fractions of a semitone.
SCALES = {
  diatonic: [2, 2, 1, 2, 2, 2, 1], ionian: [2, 2, 1, 2, 2, 2, 1], major: [2, 2, 1, 2, 2, 2, 1],
  dorian: [2, 1, 2, 2, 2, 1, 2], phrygian: [1, 2, 2, 2, 1, 2, 2], lydian: [2, 2, 2, 1, 2, 2, 1],
  mixolydian: [2, 2, 1, 2, 2, 1, 2], aeolian: [2, 1, 2, 2, 1, 2, 2], minor: [2, 1, 2, 2, 1, 2, 2],
  locrian: [1, 2, 2, 1, 2, 2, 2], hex_major6: [2, 2, 1, 2, 2, 3], hex_dorian: [2, 1, 2, 2, 3, 2],
  hex_phrygian: [1, 2, 2, 3, 2, 2], hex_major7: [2, 2, 3, 2, 2, 1], hex_sus: [2, 3, 2, 2, 1, 2],
  hex_aeolian: [3, 2, 2, 1, 2, 2], minor_pentatonic: [3, 2, 2, 3, 2], yu: [3, 2, 2, 3, 2],
  major_pentatonic: [2, 2, 3, 2, 3], gong: [2, 2, 3, 2, 3], egyptian: [2, 3, 2, 3, 2],
  shang: [2, 3, 2, 3, 2], jiao: [3, 2, 3, 2, 2], zhi: [2, 3, 2, 2, 3], ritusen: [2, 3, 2, 2, 3],
  whole_tone: [2, 2, 2, 2, 2, 2], whole: [2, 2, 2, 2, 2, 2],
  chromatic: [1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1], harmonic_minor: [2, 1, 2, 2, 1, 3, 1],
  melodic_minor_asc: [2, 1, 2, 2, 2, 2, 1], hungarian_minor: [2, 1, 3, 1, 1, 3, 1],
  octatonic: [2, 1, 2, 1, 2, 1, 2, 1], messiaen1: [2, 2, 2, 2, 2, 2],
  messiaen2: [1, 2, 1, 2, 1, 2, 1, 2], messiaen3: [2, 1, 1, 2, 1, 1, 2, 1, 1],
  messiaen4: [1, 1, 3, 1, 1, 1, 3, 1], messiaen5: [1, 4, 1, 1, 4, 1],
  messiaen6: [2, 2, 1, 1, 2, 2, 1, 1], messiaen7: [1, 1, 1, 2, 1, 1, 1, 1, 2, 1],
  super_locrian: [1, 2, 1, 2, 2, 2, 2], hirajoshi: [2, 1, 4, 1, 4], kumoi: [2, 1, 4, 2, 3],
  neapolitan_major: [1, 2, 2, 2, 2, 2, 1], bartok: [2, 2, 1, 2, 1, 2, 2],
  bhairav: [1, 3, 1, 2, 1, 3, 1], locrian_major: [2, 2, 1, 1, 2, 2, 2],
  ahirbhairav: [1, 3, 1, 2, 2, 1, 2], enigmatic: [1, 3, 2, 2, 2, 1, 1],
  neapolitan_minor: [1, 2, 2, 2, 1, 3, 1], pelog: [1, 2, 4, 1, 4], augmented2: [1, 3, 1, 3, 1, 3],
  scriabin: [1, 3, 3, 2, 3], harmonic_major: [2, 2, 1, 2, 1, 3, 1],
  melodic_minor_desc: [2, 1, 2, 2, 1, 2, 2], romanian_minor: [2, 1, 3, 1, 2, 1, 2],
  hindu: [2, 2, 1, 2, 1, 2, 2], iwato: [1, 4, 1, 4, 2], melodic_minor: [2, 1, 2, 2, 2, 2, 1],
  diminished2: [2, 1, 2, 1, 2, 1, 2, 1], marva: [1, 3, 2, 1, 2, 2, 1],
  melodic_major: [2, 2, 1, 2, 1, 2, 2], indian: [4, 1, 2, 3, 2], spanish: [1, 3, 1, 2, 1, 2, 2],
  prometheus: [2, 2, 2, 5, 1], diminished: [1, 2, 1, 2, 1, 2, 1, 2], todi: [1, 2, 3, 1, 1, 3, 1],
  leading_whole: [2, 2, 2, 2, 2, 1, 1], augmented: [3, 1, 3, 1, 3, 1],
  purvi: [1, 3, 2, 1, 1, 3, 1], chinese: [4, 2, 1, 4, 1], lydian_minor: [2, 2, 2, 1, 1, 2, 2],
  blues_major: [2, 1, 1, 3, 2, 3], blues_minor: [3, 2, 1, 1, 3, 2],
  lydian_dominant: [2, 2, 2, 1, 2, 1, 2], acoustic: [2, 2, 2, 1, 2, 1, 2],
  altered: [1, 2, 1, 2, 2, 2, 2], phrygian_dominant: [1, 3, 1, 2, 1, 2, 2],
  double_harmonic: [1, 3, 1, 2, 1, 3, 1], byzantine: [1, 3, 1, 2, 1, 3, 1],
  cargah: [2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906],
  buselik: [2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  buselik_2: [2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  kurdi: [0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  rast: [2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132],
  acemli_rast: [2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038],
  ussak: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  bayati: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  bayati_2: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  isfahan: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  isfahan_2: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  hicaz_humayun: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  hicaz_humayun_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  hicaz: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  hicaz_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038],
  uzzal: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  uzzal_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  zirguleli_hicaz: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  zirguleli_hicaz_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  huseyni: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  huseyni_2: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  muhayyer: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  gulizar: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  neva: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  neva_2: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038],
  tahir: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  tahir_2: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038],
  karcigar: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038],
  suznak: [2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  suznak_2: [2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  mahur: [2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906],
  acem_asiran: [2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906],
  nihavend: [2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  nihavend_2: [2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  sultani_yegah: [2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  sultani_yegah_2: [2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  kurdili_hicazkar: [0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  kurdili_hicazkar_2: [0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  kurdili_hicazkar_3: [0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038],
  kurdili_hicazkar_4: [0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  kurdili_hicazkar_5: [0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  zirguleli_suznak: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  zirguleli_suznak_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  zirguleli_suznak_3: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038],
  hicazkar: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  hicazkar_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  evcara: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  evcara_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 1.8113207547169812],
  evcara_3: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906],
  evcara_4: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132],
  suzidil: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  suzidil_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  sedaraban: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  sedaraban_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  segah: [1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  segah_2: [1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  huzzam: [1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  huzzam_2: [1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  bayati_araban: [1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  acem_kurdi: [0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038],
  sehnaz: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038],
  sehnaz_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  sehnaz_3: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  sehnaz_4: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  saba: [1.8113207547169812, 1.1320754716981132, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  dugah: [1.8113207547169812, 1.1320754716981132, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  dugah_2: [1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  evic: [1.1320754716981132, 2.0377358490566038, 1.8113207547169812],
  evic_2: [1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132],
  bestenigar: [1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  ferahnak: [1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  sevkefza: [2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906],
  sevkefza_2: [2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  sevkefza_3: [2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 1.1320754716981132, 2.716981132075472, 1.1320754716981132, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  ferahfeza: [2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.1320754716981132, 2.716981132075472, 1.1320754716981132],
  ferahfeza_2: [2.0377358490566038, 0.9056603773584906, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  yegah: [2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 0.9056603773584906, 2.0377358490566038],
  yegah_2: [2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038, 2.0377358490566038, 1.8113207547169812, 1.1320754716981132, 2.0377358490566038],
  natural_minor: [2, 1, 2, 2, 1, 2, 2], kumai: [2, 1, 4, 2, 3], gong_scale: [2, 2, 3, 2, 3]
}.freeze

def chord_names = CHORDS.keys.map(&:to_sym)
def scale_names = SCALES.keys

def chord(root, name = :major, invert: 0, num_octaves: 1, **_opts)
  iv = CHORDS[name.to_s] or raise ArgumentError, "unknown chord #{name.inspect} (try :major :minor :m7 :dom7 :sus4 …)"
  r = note(root)
  notes = (0...num_octaves.to_i).flat_map { |o| iv.map { |i| r + i + 12 * o } }
  ring(*chord_invert(notes, invert))
end

def chord_invert(notes, shift)
  n = notes.to_a.dup
  shift.to_i.abs.times do
    if shift.positive? then n << (n.shift + 12)
    else n.unshift(n.pop - 12)
    end
  end
  ring(*n)
end

def scale(root, name = :major, num_octaves: 1, **_opts)
  iv = SCALES[name.to_sym] or raise ArgumentError, "unknown scale #{name.inspect} (try :major :minor :minor_pentatonic :dorian …)"
  n = note(root)
  out = [n]
  num_octaves.to_i.times { iv.each { |s| out << (n += s) } }
  ring(*out)
end

DEGREES = { i: 1, ii: 2, iii: 3, iv: 4, v: 5, vi: 6, vii: 7, viii: 8 }.freeze

def __degree_index(d)
  d.is_a?(Integer) ? d : (DEGREES[d.to_s.downcase.to_sym] or raise ArgumentError, "unknown degree #{d.inspect}")
end

def degree(d, tonic, sc)
  s = scale(tonic, sc, num_octaves: 3).to_a
  s[__degree_index(d) - 1]
end

def chord_degree(d, tonic, sc = :major, number_of_notes = 4, **_opts)
  s = scale(tonic, sc, num_octaves: 4).to_a
  i = __degree_index(d) - 1
  ring(*(0...number_of_notes).map { |k| s[i + 2 * k] })
end

# ---- rings and helpers ------------------------------------------------------------

class Ring
  include Enumerable
  def initialize(a) = @a = a.to_a
  def [](i, len = nil)
    return Ring.new(@a[i, len] || []) if len
    return Ring.new(@a[i] || []) if i.is_a?(Range)
    @a.empty? ? nil : @a[i.to_i % @a.size]
  end
  def each(&b) = @a.each(&b)
  def size = @a.size
  alias length size
  def to_a = @a.dup
  alias to_ary to_a
  def ring = self
  def tick(k = :___default, **o) = self[tick_counter_advance(k, o)]
  def look(k = :___default, **_o) = self[__ctx[:ticks].fetch(k, 0)]
  def choose = (i = __ctx[:rng].rand_i!(@a.size)) && (@a.empty? ? nil : @a[i % @a.size])
  def pick(n = 1) = Ring.new(Array.new(n) { choose })
  def shuffle = Ring.new(__ctx[:rng].shuffle(@a))
  def reverse = Ring.new(@a.reverse)
  def rotate(n = 1) = Ring.new(@a.rotate(n))
  def mirror = Ring.new(@a + @a.reverse)
  def reflect = Ring.new(@a + @a.reverse.drop(1))
  def repeat(n = 2) = Ring.new(@a * n.to_i)
  def stretch(n) = Ring.new(@a.flat_map { |x| [x] * n.to_i })
  def take(n) = Ring.new(Array.new(n.to_i) { |i| self[i] })
  def drop(n) = Ring.new(@a.drop(n))
  def butlast = Ring.new(@a[0...-1])
  def butfirst = Ring.new(@a.drop(1))
  def first(n = nil) = n ? Ring.new(@a.first(n)) : @a.first
  def last(n = nil) = n ? Ring.new(@a.last(n)) : @a.last
  # a number moves every note: chord(:e3, :minor) + 12
  def +(o) = o.is_a?(Numeric) ? Ring.new(@a.map { |x| x.nil? ? x : x + o }) : Ring.new(@a + o.to_a)
  def -(o) = o.is_a?(Numeric) ? Ring.new(@a.map { |x| x.nil? ? x : x - o }) : Ring.new(@a - o.to_a)
  def scale(f) = Ring.new(@a.map { |x| x * f })
  def ==(o) = o.respond_to?(:to_a) && @a == o.to_a
  def to_s = "(ring #{@a.map(&:inspect).join(', ')})"
  alias inspect to_s
  def method_missing(m, *a, &b)
    r = @a.respond_to?(m) ? @a.send(m, *a, &b) : super
    r.is_a?(Array) ? Ring.new(r) : r
  end
  def respond_to_missing?(m, p = false) = @a.respond_to?(m, p) || super
end

def tick_counter_advance(k, o = {})
  t = __ctx[:ticks]
  t[k] = t.fetch(k, -1) + (o[:step] || 1)
  t[k] = o[:offset] + t[k] if o[:offset] && t[k] == (o[:step] || 1) - 1
  t[k]
end

class Array
  def ring = Ring.new(self)
  def tick(k = :___default, **o) = Ring.new(self).tick(k, **o)
  def look(k = :___default, **o) = Ring.new(self).look(k, **o)
  def choose = Ring.new(self).choose
end

class Range
  def ring = Ring.new(to_a)
  def tick(*a, **o) = ring.tick(*a, **o)
  def choose = ring.choose
end

def tick(k = :___default, **o) = tick_counter_advance(k.is_a?(Symbol) ? k : k.to_s.to_sym, o)
def look(k = :___default, **_o) = __ctx[:ticks].fetch(k, 0)
def tick_reset(k = :___default) = __ctx[:ticks].delete(k) && nil
def tick_reset_all = __ctx[:ticks].clear && nil
def tick_set(k, v = nil)
  k, v = :___default, k if v.nil?
  __ctx[:ticks][k] = v
  nil
end

def ring(*a) = Ring.new(a)
def knit(*a) = Ring.new(a.each_slice(2).flat_map { |v, n| [v] * n.to_i })
def bools(*a) = Ring.new(a.map { |x| x == true || x == 1 })

def range(s, e, step_or_opts = 1, step: nil, inclusive: false, **_ignored)
  st = (step || (step_or_opts.is_a?(Numeric) ? step_or_opts : 1)).to_f.abs
  raise ArgumentError, "range step must be above 0" if st.zero?
  out = []
  x = s.to_f
  if e >= s
    while inclusive ? x <= e + 1e-9 : x < e - 1e-9
      out << x
      x += st
    end
  else
    while inclusive ? x >= e - 1e-9 : x > e + 1e-9
      out << x
      x -= st
    end
  end
  Ring.new(out.map { |v| v == v.round && s.is_a?(Integer) && st == st.round ? v.round : v })
end
def stretch(*args)
  raise ArgumentError, "stretch needs an even number of arguments, you passed: #{args.size}" unless args.size.even?
  Ring.new(args.each_slice(2).flat_map do |vals, n|
    vals = [vals] unless vals.respond_to?(:flat_map)
    knit(*vals.flat_map { |v| [v, n] }).to_a
  end)
end

def line(s, f, steps: 4, inclusive: false)
  n = steps.to_i
  return ring(s) if n <= 1
  d = inclusive ? (f - s).to_f / (n - 1) : (f - s).to_f / n
  Ring.new(Array.new(n) { |i| s + d * i })
end

# spread is Sonic Pi's Bjorklund: the same hits in the same places.
def __redistribute(v1, v2)
  out = []
  out.unshift(v1.shift + v2.shift) while !v1.empty? && !v2.empty?
  v1.empty? ? [out, v2] : [out, v1]
end
def spread(hits, total, rotate: nil, **_o)
  hits, total = hits.to_i, total.to_i
  return Ring.new([true] * total) if hits >= total
  return Ring.new([false] * total) if hits <= 0
  v1, v2 = __redistribute([[true]] * hits, [[false]] * (total - hits))
  v1, v2 = __redistribute(v1, v2) while v2.length > 1
  res = (v1 + v2).flatten
  if rotate.is_a?(Numeric)
    n = rotate.abs
    while n > 0
      n -= 1 if res.rotate!.first == true
    end
  end
  Ring.new(res)
end

def quantise(n, step) = (n.to_f / step).round * step
alias quantize quantise
def factor?(a, b) = (a % b).zero?

# randomness: deterministic per thread, like Sonic Pi
def rrand(a, b, step: nil, **_o)
  a, b, q = note(a), note(b), step
  return q ? quantise(a, q) : a if a == b
  r = __ctx[:rng].rand!((a - b).abs) + [a, b].min
  q ? quantise(r, q) : r
end
def __range_args(r) = [r.begin.to_f, r.end.to_f]
def rrand_i(a, b, **_o)
  a, b = note(a), note(b)
  return a if a == b
  __ctx[:rng].rand_i!((a - b).abs.to_i + 1) + [a, b].min
end
def rand(m = 1)
  return 0.0 if m == 0
  m.is_a?(Range) ? rrand(note(m.min), note(m.max)) : __ctx[:rng].rand!(m)
end
def rand_i(m = 2)
  return 0 if m == 0
  m.is_a?(Range) ? rrand_i(m.min, m.max) : __ctx[:rng].rand_i!(note(m))
end
def rand_look(*a) = (r = rand(*a)) && rand_back && r
def dice(n = 6) = rrand_i(1, n)
def one_in(n) = n.to_i < 1 ? false : rrand_i(1, n.to_i) == 1

# on runs its block only when the condition is true (Sonic Pi's `on`).
def on(cond, &blk) = cond ? blk.call : nil
def choose(list = nil) = list.nil? ? ->(c) { c.to_a.choose } : list.to_a.choose
# pick with no list is a sample filter: sample "tabla_", pick
def pick(list = nil, n = 1, **_o)
  return ->(names) { [choose(names)] } if list.nil?
  Ring.new(Array.new(n) { choose(list) })
end
def shuffle(list) = list.respond_to?(:shuffle) ? list.shuffle : list.to_a.shuffle
def use_random_seed(s)
  r = __ctx[:rng]
  r.seed, r.idx, r.nidx = s, 0, 0
  nil
end
def with_random_seed(s, &blk)
  r = __ctx[:rng]
  os, oi, on = r.seed, r.idx, r.nidx
  r.seed, r.idx, r.nidx = s, 0, 0
  blk.call
ensure
  r.seed, r.idx, r.nidx = os, oi, on if r
end
def rand_reset = (__ctx[:rng].idx = 0) && nil
def rand_skip(n = 1) = (__ctx[:rng].idx += n) && __ctx[:rng].peek

# ---- sound ---------------------------------------------------------------------------

# Effects that play the block as it is (none: the autotuner is our own design).
FX_DRY = %i[].freeze

def __with(key, val, &blk)
  c = __ctx
  old = c[key]
  c[key] = val
  blk.call
ensure
  c[key] = old if c
end

# use_synth :sfz, file: "~/sounds/piano.sfz" plays an SFZ instrument with
# the built-in sample player: no plug-in needed. Notes are played as on any
# synth; vel: (0 to 1) picks the velocity layer, amp: the level.
$__sfz = {}
def __sfz_use(file)
  raise ArgumentError, "use_synth :sfz needs its instrument: use_synth :sfz, file: \"~/sounds/piano.sfz\"" unless file.is_a?(String) && !file.strip.empty?
  path = file.strip
  id = ($__sfz[path] ||= $__sfz.size + 1)
  __emit("zl", path, { id: id })
  id
end

def use_synth(s, file: nil, &blk)
  raise ArgumentError, "use_synth does not take a block, use with_synth" if blk
  if s.to_s.sub(/\A:/, "") == "sfz"
    __top_set(:sfz, __sfz_use(file))
    return __top_set(:synth, :sfz)
  end
  raise ArgumentError, "file: goes with use_synth :sfz" if file
  __top_set(:synth, __synth_name(s))
end

def with_synth(s, file: nil, &blk)
  if s.to_s.sub(/\A:/, "") == "sfz"
    id = __sfz_use(file)
    return __with(:sfz, id) { __with(:synth, :sfz, &blk) }
  end
  __with(:synth, __synth_name(s), &blk)
end

# __sfz_play plays a note on the SFZ instrument in use.
def __sfz_play(n, o, c)
  n = 52 if n == :__none
  nn = note(o.key?(:note) ? o[:note] : n)
  return nil if nn.nil?
  unless c[:sfz]
    __warn_once("sfznone", "synth :sfz needs an instrument first: use_synth :sfz, file: \"piano.sfz\"; the note is skipped")
    return nil
  end
  nn += c[:transpose] + c[:octave] * 12
  bpm = c[:bpm]
  env = %i[attack decay sustain]
  held = env.any? { |k| o.key?(k) } ? env.sum { |k| __beats(o, k, bpm) || 0.0 } : 60.0 / bpm
  ev = { n: nn.to_f, amp: (o[:amp] || 1).to_f, pan: (o[:pan] || 0).to_f, s: held, zi: c[:sfz],
         gv: (o[:vel] || o[:velocity] || 0.8).to_f.clamp(0.0, 1.0) }
  ev[:r] = __beats(o, :release, bpm) if o.key?(:release)
  ev[:a] = __beats(o, :attack, bpm) if o.key?(:attack)
  cut = o[:cutoff] || o[:lpf]
  ev[:cutoff] = cut.to_f if cut.is_a?(Numeric)
  ev[:bus] = c[:bus] if c[:bus]
  __sends(ev, c)
  id = __node_id
  ev[:id] = id
  # a number from 0 up to 1 for instruments that pick a sample by chance;
  # it comes from the note's number, so the code's own random numbers are
  # left as they were
  ev[:zr] = (id * 0.6180339887) % 1.0
  __emit("p", "sfz", ev)
  th = $__cur
  SusynthNode.new(:synth, :sfz, th && th.time + held, [id])
end

def current_synth = __ctx[:synth]
def synth_names = $__synths.map(&:to_sym)
def sample_names(*_a) = Ring.new($__samples.map(&:to_sym))
def all_sample_names = sample_names
def fx_names = $__fxunits.map(&:to_sym)

SOUND_IN = %w[sound_in sound_in_stereo].freeze
SAMPLE_PLAYERS = %w[mono_player stereo_player basic_mono_player basic_stereo_player].freeze

# __synth_name gives the synth to play: the name asked for, or :beep with a
# warning when susynth-sonicpi hasn't got it, so the music carries on.
def __synth_name(s)
  n = s.to_s
  n = n.sub(/\A:/, "") if n.start_with?(":")
  return n.to_sym if $__synths.empty? || $__synthset.key?(n) || SOUND_IN.include?(n) || SAMPLE_PLAYERS.include?(n)
  __warn_once("syn#{n}", "synth #{s.inspect} isn't in susynth-sonicpi; :beep plays instead")
  :beep
end

def __check_synth(s) = __synth_name(s)

def use_synth_defaults(**o) = __top_set(:sdef, o)
def use_merged_synth_defaults(**o) = __top_set(:sdef, __ctx[:sdef].merge(o))
def with_synth_defaults(**o, &blk) = __with(:sdef, o, &blk)
def with_merged_synth_defaults(**o, &blk) = __with(:sdef, __ctx[:sdef].merge(o), &blk)
def use_sample_defaults(**o) = __top_set(:smpdef, o)
def use_merged_sample_defaults(**o) = __top_set(:smpdef, __ctx[:smpdef].merge(o))
def with_sample_defaults(**o, &blk) = __with(:smpdef, o, &blk)
def use_transpose(n) = __top_set(:transpose, n)
def with_transpose(n, &blk) = __with(:transpose, n, &blk)
def current_transpose = __ctx[:transpose]
def use_octave(n) = __top_set(:octave, n)
def with_octave(n, &blk) = __with(:octave, n, &blk)

def with_fx(name, reps: 1, **opts, &blk)
  name = if name.is_a?(Symbol)
           $__fxname[name] ||= name.to_s.sub(/\A:/, "").sub(/\Afx_/, "").to_sym
         else
           name.to_s.sub(/\A:/, "").sub(/\Afx_/, "").to_sym
         end
  opts = opts.dup
  return __with_fx_unit(name, reps, opts, &blk) if $__fxunitset.key?(name.name)
  node = SusynthNode.new(:fx, name, nil, [], opts)
  msg = FX_DRY.include?(name) ? "does nothing in susynth-sonicpi" : "isn't available in susynth-sonicpi"
  __warn_once("fx#{name}", "with_fx #{name.inspect} #{msg}; the block plays without it")
  r = nil
  reps.to_i.times { r = blk.call(node) }
  r
end

# $__fxunits are the effects that run as units on a bus of their own (the
# list comes from Go with the catalogue). The block's notes and samples go
# to the unit's bus; units inside units feed the one around them.
$__fxunits = []
$__fxunitset = {} # $__fxunits, to look up
$__fxname = {} # :fx_reverb's name as with_fx takes it (:reverb), worked out once

def __with_fx_unit(name, reps, opts, &blk)
  c = __ctx
  id = __node_id
  outer = c[:bus]
  # the options that are numbers (true and false are 1 and 0), in one pass
  num = {}
  opts.each do |k, v|
    if v.is_a?(Numeric)
      num[k] = v.to_f
    elsif v == true
      num[k] = 1
    elsif v == false
      num[k] = 0
    end
  end
  # sidechain: :kick has the effect listen to the loop :kick in place of
  # its own input: a compressor then turns this block's sound down when
  # the kick hits. The loop's name rides after the effect's.
  if (sc = opts[:sidechain])
    if name.to_s == "compressor" || name.to_s.start_with?("plugin:")
      name = "#{name}\x1f#{__sidechain_name(sc)}"
    else
      __warn_once("sc#{name}", "sidechain: is for with_fx :compressor and effect plug-ins that have a sidechain input; :#{name} takes no notice of it")
    end
  end
  if name == :record || name == "record"
    b = __buffer_of(opts[:buffer])
    unless b
      __warn_once("fxrecord", "with_fx :record does nothing in susynth-sonicpi without a buffer: (buffer(:name, seconds)); the block plays without it")
      r = nil
      reps.to_i.times { r = blk.call(SusynthNode.new(:fx, name, nil, [], opts)) }
      return r
    end
    num[:buffer] = b.id.to_f
    num[:seconds] = b.seconds
  end
  th = $__cur
  bpm = c[:bpm].to_f
  # the effect's two lines (it starts, it closes) both come from the line
  # that called with_fx: it is looked for once (as __fx_emit would)
  line = nil
  if th && !__silent?(th)
    line = __buffer_line(caller_locations(1, 3))
    line = __buffer_line(caller_locations(1, 12)) if line.zero?
  end
  if th
    kv = { id: id, parent: outer.to_i, bpm: bpm }
    num.each { |k, v| kv[k] = v } # as merge: a key already there keeps its place
    __fx_emit("f", name, kv, line)
  end
  node = SusynthNode.new(:fx, name, nil, [id], opts)
  node.unit!
  c[:bus] = id
  r = nil
  begin
    if (n = reps.to_i) == 1
      r = blk.call(node)
    else
      n.times { r = blk.call(node) }
    end
  ensure
    c[:bus] = outer
    __fx_emit("fc", name, { id: id }, line) if $__cur
  end
  r
end

# line is the line of the code the effect is for, if the caller has it.
def __fx_emit(kind, name, kv, line = nil)
  th = __need_thread("play")
  return if __silent?(th)
  unless line
    # the code is nearly always within three frames (__with_fx_unit, with_fx)
    line = __buffer_line(caller_locations(2, 3))
    line = __buffer_line(caller_locations(2, 12)) if line.zero?
  end
  s = __kv(kv)
  __send_ev(format("%.6f", th.time), __tname(th), line, kind, name, s, th.run_id.to_i)
end

def __beats(o, k, bpm) = o.key?(k) ? o[k].to_f * 60.0 / bpm : nil

# __fx gives a sample its own pitch: (a shift in semitones that keeps the
# speed): the voice shifts it itself, the way Sonic Pi's sample player does.
# Every with_fx effect runs as a unit on a bus of its own (__with_fx_unit).
def __fx(out, _bpm, sample: false, pitch: 0)
  if sample && pitch.is_a?(Numeric) && pitch != 0
    { k: 12, mix: 1.0, org: 0.0, off: 0, inv: 0, a: pitch.to_f, dl: 100.0 }.each { |k, v| out[:"x0#{k}"] = v }
  end
  out
end

def __emit(kind, name, o, delay = 0.0)
  th = __need_thread(kind == "s" ? "sample" : "play")
  # the caller's caller is nearly always the code itself: one frame first
  l = caller_locations(2, 1)&.first
  line = l && l.path == "buffer" ? l.lineno : __buffer_line(caller_locations(2, 12))
  kv = __kv(o)
  return if __silent?(th)
  __send_ev(format("%.6f", th.time + delay), __tname(th), line, kind, name, kv, th.run_id.to_i)
end

# A node stands for a sound that has started (a note, a sample or an effect),
# so code that keeps hold of one (s = play 60 ... control s, note: 65) runs.
class SusynthNode
  attr_reader :kind, :name, :t_end, :ids, :opts
  def initialize(kind, name, t_end, ids = [], opts = nil)
    @kind, @name, @t_end, @ids, @opts = kind, name, t_end, ids, opts
  end
  def unit! = (@unit = true)
  def unit? = !!@unit
  def control(**o) = Object.send(:control, self, **o)
  def kill(**_o) = Object.send(:kill, self)
  def pause(**_o) = nil
  def run(**_o) = nil
  def live? = $__cur.nil? || @t_end.nil? || $__cur.time < @t_end
  alias alive? live?
  alias running? live?
  def destroyed? = !live?
  def paused? = false
  def to_s = "(node #{@kind} #{@name})"
  alias inspect to_s
end

def play(n = :__none, *rest, **opts, &_blk)
  opts = rest.first.merge(opts) if rest.first.is_a?(Hash)
  if n.is_a?(Hash)
    opts = n.merge(opts)
    n = :__none
  end
  if n.is_a?(Array) || n.is_a?(Ring)
    nodes = n.to_a.map { |x| play(x, **opts) }.compact
    return nil if nodes.empty?
    return SusynthNode.new(:synth, nodes.first.name, nodes.map(&:t_end).compact.max, nodes.flat_map(&:ids))
  end
  none = n == :__none
  n = 52 if none
  c = __ctx
  o = c[:sdef].merge(opts)
  return nil if o.key?(:on) && !o[:on]
  sn = o.delete(:synth) || c[:synth]
  __warn_once("outbus", "out_bus: / in_bus: aren't in susynth-sonicpi; the sound goes to the main mix") if o.key?(:out_bus) || o.key?(:in_bus)
  if (pl = c[:plugin]) && !opts.key?(:synth) && __cap?(:plugins)
    return __plugin_play(pl, none ? :__none : n, opts, c)
  end
  return __sfz_play(none ? :__none : n, o, c) if sn.to_s == "sfz"
  if SAMPLE_PLAYERS.include?(sn.to_s)
    # mono_player and stereo_player play a sample file through synth
    return nil unless (path = o[:path])
    return sample(path, **o.except(:path, :note, :on))
  end
  s = __synth_name(sn)
  o = $__ndef[s.to_s].merge(o) if $__ndef.key?(s.to_s)
  if SOUND_IN.include?(s.to_s)
    unless __cap?(:sound_in)
      __warn_once("sndin", "synth #{s.inspect} needs live audio input; turn on Audio input in Settings (Linux, for now). It is skipped")
      return nil
    end
    # Sonic Pi's sound_in holds for its sustain (1 beat) with no release
    o = { sustain: 1, release: 0 }.merge(o)
    n = 60
    none = false
  end
  n = $__nnote[s.to_s] if none && $__nnote.key?(s.to_s)
  nn = note(o.key?(:note) ? o.delete(:note) : n)
  return nil if nn.nil?
  nn += c[:transpose] + c[:octave] * 12
  bpm = c[:bpm]
  ev = { n: nn.to_f, amp: (o[:amp] || 1).to_f, pan: (o[:pan] || 0).to_f }
  # written out, not walked: this runs for every note
  ev[:a] = o[:attack].to_f * 60.0 / bpm if o.key?(:attack)
  ev[:d] = o[:decay].to_f * 60.0 / bpm if o.key?(:decay)
  ev[:s] = o[:sustain].to_f * 60.0 / bpm if o.key?(:sustain)
  if o.key?(:release)
    ev[:r] = o[:release].to_f * 60.0 / bpm
  else
    ev[:r] ||= 60.0 / bpm
  end
  ev[:al] = o[:attack_level].to_f if o.key?(:attack_level)
  ev[:dl] = o[:decay_level].to_f if o.key?(:decay_level)
  ev[:sl] = o[:sustain_level].to_f if o.key?(:sustain_level)
  ev[:cal] = o[:cutoff_attack_level].to_f if o.key?(:cutoff_attack_level)
  ev[:cdl] = o[:cutoff_decay_level].to_f if o.key?(:cutoff_decay_level)
  ev[:csl] = o[:cutoff_sustain_level].to_f if o.key?(:cutoff_sustain_level)
  ev[:ca] = o[:cutoff_attack].to_f * 60.0 / bpm if o.key?(:cutoff_attack)
  ev[:cd] = o[:cutoff_decay].to_f * 60.0 / bpm if o.key?(:cutoff_decay)
  ev[:cs] = o[:cutoff_sustain].to_f * 60.0 / bpm if o.key?(:cutoff_sustain)
  ev[:cr] = o[:cutoff_release].to_f * 60.0 / bpm if o.key?(:cutoff_release)
  ev[:cmin] = o[:cutoff_min].to_f if o.key?(:cutoff_min)
  ev[:ec] = o[:env_curve].to_f if o[:env_curve].is_a?(Numeric)
  ev[:cutoff] = o[:cutoff].to_f if o[:cutoff]
  ev[:res] = o[:res].to_f if o[:res]
  ev[:bus] = c[:bus] if c[:bus]
  __sends(ev, c)
  ev[:o_input] = o[:input].to_f if SOUND_IN.include?(s.to_s) && o[:input]
  __synth_opts(ev, s.to_s, o, bpm)
  __fx(ev, bpm)
  id = __node_id
  ev[:id] = id
  __slides(o, ev, bpm)
  __emit("p", s, ev)
  th = $__cur
  SusynthNode.new(:synth, s, th && th.time + ev[:a].to_f + ev[:d].to_f + ev[:s].to_f + ev[:r].to_f, [id])
end

def synth(name, *rest, **opts, &blk)
  opts = rest.first.merge(opts) if rest.first.is_a?(Hash)
  return play(**opts, &blk) if name.nil?
  play(opts.key?(:note) ? opts[:note] : :__none, synth: name, **opts.except(:note))
end

# SYNTH_OPTS are the synth-specific options the voices read, as the event
# key each goes under.
SYNTH_OPTS = { detune: :det, divisor: :div, depth: :dep, vel: :vel, vibrato_rate: :vr, vibrato_depth: :vd,
               vibrato_delay: :vdl, vibrato_onset: :von, pulse_width: :pw, dpulse_width: :dpw }.freeze

# The voices ported straight from Sonic Pi's own designs
# (internal/synth/native.go) take their options by Sonic Pi's names.
# The ported synths, the notes they play when none is named, the defaults of
# their designs and the options that are lengths of time all come from Go
# (internal/synth/catalogue.go) when Ruby starts: see the "cat" message.
$__nat = {}
$__nnote = {}
$__ndef = {}
$__beatset = {} # the options that are lengths of time, to look up
$__osym = {} # :o_cutoff for :cutoff, made once

# The mod_ synths sweep their note up by mod_range semitones on an
# oscillator (a pulse by default) one mod_phase beats long.
def __synth_opts(ev, synth, o, bpm)
  if o.any? { |k, _| SYNTH_OPTS.key?(k) }
    SYNTH_OPTS.each { |k, d| ev[d] = o[k].to_f if o[k].is_a?(Numeric) }
  end
  if $__nat.key?(synth)
    # these voices are Sonic Pi's own designs and read every option by name
    o.each do |k, val|
      next unless val.is_a?(Numeric) || val == true || val == false
      val = val == true ? 1 : (val == false ? 0 : val)
      val = val.to_f * 60.0 / bpm if $__beatset.key?(k)
      ev[$__osym[k] ||= :"o_#{k}"] = val.to_f
    end
  end
  return unless synth.start_with?("mod_")
  ev[:mr] = (o[:mod_range] || 5).to_f
  ev[:mp] = (o[:mod_phase] || 0.25).to_f * 60.0 / bpm
  ev[:mw] = (o[:mod_wave] || 1).to_i
  ev[:mpw] = (o[:mod_pulse_width] || 0.5).to_f
  ev[:moff] = (o[:mod_phase_offset] || 0).to_f
  ev[:minv] = o[:mod_invert_wave].to_f if o[:mod_invert_wave]
end

def play_chord(notes, **opts) = play(notes.to_a, **opts)

# These two sleep between notes, so a loop is often stopped in the middle
# of one. They walk the notes with while, not each: an exception that ends
# a replaced loop (__end_fiber) and passes over each on its way out leaves
# 23 KB behind for good in WebAssembly.
def play_pattern(notes, **opts)
  ns = notes.to_a
  i = 0
  while i < ns.size
    play(ns[i], **opts)
    sleep 1
    i += 1
  end
  nil
end

def play_pattern_timed(notes, times, **opts)
  ts = times.is_a?(Numeric) ? [times] : times.to_a
  ns = notes.to_a
  i = 0
  while i < ns.size
    play(ns[i], **opts)
    sleep ts[i % ts.size]
    i += 1
  end
  nil
end

SAMPLE_EXT = /\.(wav|wave|aif|aiff|flac|ogg|oga|mp3)\z/i

# __sample_path? is true for a string that names a file or folder rather
# than filtering the built-in sample names.
def __sample_path?(s) = s.include?("/") || s.include?("\\") || s.start_with?("~") || s.match?(SAMPLE_EXT)

# __sample_filter picks a built-in sample the way Sonic Pi's filters do:
# every string or symbol must be part of the name, a number picks the nth
# match and a proc (or lambda) narrows the list.
def __sample_filter(args)
  idx = 0
  list = $__samples.sort
  args.each do |a|
    case a
    when Integer then idx = a
    when String, Symbol then list = list.select { |n| n.include?(a.to_s) }
    when Regexp then list = list.select { |n| n.match?(a) }
    when Proc then list = Array(a.call(list)).map(&:to_s)
    end
  end
  list.empty? ? nil : list[idx % list.size]
end

def sample(name = nil, *rest, **opts, &_blk)
  idx = rest.first.is_a?(Integer) ? rest.first : nil
  c = __ctx
  o = c[:smpdef].merge(opts)
  return nil if o.key?(:on) && !o[:on]
  name = name.first if name.is_a?(Array) && name.size == 1
  case name
  when SusynthBuffer
    n = name.sample_name
  when Symbol
    n = name.to_s
    if !$__sampleset.key?(n) && $__buffers.key?(n)
      n = $__buffers[n].sample_name # a recording by its name: sample :take
    elsif !$__samples.empty? && !$__sampleset.key?(n)
      __warn_once("smp#{n}", "sample #{name.inspect} isn't in susynth-sonicpi yet; it is skipped")
      return nil
    end
  when String
    if __sample_path?(name) && rest.none? { |a| a.is_a?(String) || a.is_a?(Proc) || a.is_a?(Symbol) }
      n = name
    else
      args = (__sample_path?(name) ? [] : [name]) + rest
      n = __sample_filter(args)
      idx = nil
      unless n
        __warn_once("smpf#{args.inspect}", "no built-in sample matches #{args.map(&:inspect).join(', ')}; it is skipped")
        return nil
      end
    end
  when nil
    return nil
  else raise ArgumentError, "sample needs a name like :bd_haus or a path to a .wav file"
  end
  __warn_once("outbus", "out_bus: / in_bus: aren't in susynth-sonicpi; the sound goes to the main mix") if o.key?(:out_bus) || o.key?(:in_bus)
  bpm = c[:bpm]
  st, fi = __sample_region(o)
  ev = { amp: (o[:amp] || 1).to_f * (o[:pre_amp] || 1).to_f, pan: (o[:pan] || 0).to_f, rate: __sample_rate(n, o, bpm) }
  ev[:st] = st.round(6) if st != 0
  ev[:fi] = fi.round(6) if fi != 1
  ev[:i] = idx if idx
  cut = o[:cutoff] || o[:lpf]
  ev[:cutoff] = cut.to_f if cut.is_a?(Numeric)
  ev[:hpf] = o[:hpf].to_f if o[:hpf].is_a?(Numeric)
  ev[:res] = o[:res].to_f if o[:res]
  # written out, not walked: this runs for every sample
  ev[:a] = o[:attack].to_f * 60.0 / bpm if o.key?(:attack)
  ev[:d] = o[:decay].to_f * 60.0 / bpm if o.key?(:decay)
  ev[:s] = o[:sustain].to_f * 60.0 / bpm if o.key?(:sustain)
  ev[:r] = o[:release].to_f * 60.0 / bpm if o.key?(:release)
  ev.delete(:s) if ev[:s] && ev[:s] < 0 # sustain: -1 is Sonic Pi's "to the end"
  __warn_once("smpon", "sample onset: isn't in susynth-sonicpi; the whole sample plays") if o[:onset]
  ev[:bus] = __ctx[:bus] if __ctx[:bus]
  __sends(ev, __ctx)
  pitch = o[:pitch]
  # pitch_stretch: fits the sample to that many beats as beat_stretch: does,
  # and shifts the pitch back by as much as the speed moved it, so the
  # tempo changes and the pitch does not (a time-stretch, as in Sonic Pi)
  # stretch_mode: :tones or :beats does it a better way than grains: a
  # stretched copy of the sample is worked out once and played as it is.
  if (ps = o[:pitch_stretch]) && ps.to_f > 0 && (d = __sample_seconds(n))
    k = d / (ps.to_f * 60.0 / bpm)
    if (mode = __stretch_mode(o[:stretch_mode])) > 0
      ev[:stk], ev[:stm] = k, mode
    elsif k > 0
      pitch = (pitch || 0).to_f - 12 * Math.log2(k)
    end
  elsif o[:stretch_mode]
    __warn_once("stmode", "stretch_mode: goes with pitch_stretch: (the beats to fit the sample to); alone it does nothing")
  end
  __fx(ev, bpm, sample: true, pitch: pitch)
  id = __node_id
  ev[:id] = id
  __slides(o, ev, bpm)
  __emit("s", n, ev)
  SusynthNode.new(:sample, n, nil, [id])
end

# __sample_region is the part of a sample to play, as fractions: start:,
# finish:, and slice: of num_slices: (16 by default).
def __sample_region(o)
  st = (o[:start] || 0).to_f
  fi = (o[:finish] || 1).to_f
  if o.key?(:slice) && !o[:slice].nil?
    n = (o[:num_slices] || 16).to_i
    n = 16 if n <= 0
    sl = o[:slice]
    sl = __ctx[:rng].rand_i!(n) if sl == :rand
    sl = sl.to_i % n
    a, w = sl.to_f / n, 1.0 / n
    st, fi = a + st * w, a + fi * w
  end
  [st.clamp(0.0, 1.0), fi.clamp(0.0, 1.0)]
end

# __stretch_mode is stretch_mode: as the number the engine takes: 0 for
# grains (Sonic Pi's way), 1 for :tones, 2 for :beats.
def __stretch_mode(m)
  case m.to_s
  when "", "grain", "grains" then 0
  when "tones", "tone" then 1
  when "beats", "beat" then 2
  else raise ArgumentError, "stretch_mode: is :tones (melodies, chords, voices), :beats (drums) or :grain (as Sonic Pi does it), not #{m.inspect}"
  end
end

# __sample_rate is the speed to play at: rate:, rpitch: (semitones), and
# beat_stretch: (fit the whole sample to that many beats).
def __sample_rate(n, o, bpm)
  r = (o[:rate] || 1).to_f
  r *= 2**(o[:rpitch].to_f / 12) if o[:rpitch]
  bs = o[:beat_stretch] || o[:pitch_stretch]
  # a stretched copy plays at its own speed: it is already the right length
  bs = nil if o[:pitch_stretch] && !o[:beat_stretch] && __stretch_mode(o[:stretch_mode]) > 0
  if bs && bs.to_f > 0 && (d = __sample_seconds(n))
    r *= d / (bs.to_f * 60.0 / bpm)
  end
  r
end

def __sample_seconds(name)
  name = name.to_s.sub(/\A:/, "")
  if name.start_with?("@rec") && (b = $__buffers.values.find { |x| x.sample_name == name })
    return b.seconds
  end
  $__sdur[name]
end

# sample_duration is how many beats a sample plays for at the current bpm,
# with the same options sample takes.
def sample_duration(name = nil, *rest, **opts)
  opts = rest.first.merge(opts) if rest.first.is_a?(Hash)
  n = name.is_a?(String) && !__sample_path?(name) ? __sample_filter([name] + rest) : name
  d = __sample_seconds(n.to_s) or return 1.0
  bpm = current_bpm
  o = __ctx[:smpdef].merge(opts)
  st, fi = __sample_region(o)
  r = __sample_rate(n, o, bpm).abs
  r = 1.0 if r.zero?
  secs = d * (fi - st).abs / r
  if o.key?(:sustain) && o[:sustain].to_f >= 0
    secs = [secs, (o[:attack].to_f + o[:decay].to_f + o[:sustain].to_f + o[:release].to_f) * 60.0 / bpm].min
  end
  secs * bpm / 60.0
end
def load_sample(*_a) = nil
def load_samples(*_a) = nil
def sample_free(*_a) = nil
def sample_free_all = nil

$__node_id = 0
def __node_id = ($__node_id += 1)

# __slides adds the slide times (in seconds) a sound starts with or a
# control asks for: note_slide: (nsl), amp_slide: (asl), pan_slide: (psl),
# cutoff_slide: (cusl), rate_slide: (rsl). slide: sets them all. Written
# out, not walked from a table: this runs for every note.
def __slides(o, ev, bpm)
  sl = o[:slide]
  v = o.key?(:note_slide) ? o[:note_slide] : sl
  ev[:nsl] = v.to_f * 60.0 / bpm if v
  v = o.key?(:amp_slide) ? o[:amp_slide] : sl
  ev[:asl] = v.to_f * 60.0 / bpm if v
  v = o.key?(:pan_slide) ? o[:pan_slide] : sl
  ev[:psl] = v.to_f * 60.0 / bpm if v
  v = o.key?(:cutoff_slide) ? o[:cutoff_slide] : sl
  ev[:cusl] = v.to_f * 60.0 / bpm if v
  v = o.key?(:rate_slide) ? o[:rate_slide] : sl
  ev[:rsl] = v.to_f * 60.0 / bpm if v
end

# control changes a sound that is playing: its note, amp, pan, cutoff or
# (for a sample) rate, gliding over the *_slide time.
def control(node = nil, *rest, **opts)
  opts = rest.first.merge(opts) if rest.first.is_a?(Hash)
  return nil if node.nil?
  return node.to_a.each { |x| control(x, **opts) } && nil if node.is_a?(Array) || node.is_a?(Ring)
  return nil unless node.is_a?(SusynthNode)
  if node.kind == :fx && node.unit?
    num = opts.select { |k, v| (v.is_a?(Numeric) || v == true || v == false) && !k.to_s.end_with?("_slide") }
    num = num.transform_values { |v| v == true ? 1 : (v == false ? 0 : v.to_f) }
    node.opts&.merge!(opts)
    node.ids.each { |id| __emit("c", node.name, num.merge(id: id, fx: 1, bpm: __ctx[:bpm].to_f)) }
    return nil
  end
  if node.kind == :fx
    # the effect's new settings apply to the sounds that start from now on
    node.opts&.merge!(opts.reject { |k, _| k.to_s.end_with?("_slide") })
    return nil
  end
  th = __need_thread("control")
  bpm = th.ctx[:bpm]
  ev = {}
  if opts.key?(:note)
    n = opts[:note]
    n = n.to_a.first if n.is_a?(Array) || n.is_a?(Ring)
    nn = note(n)
    ev[:n] = (nn + th.ctx[:transpose] + th.ctx[:octave] * 12).to_f if nn
  end
  %i[amp pan cutoff rate].each { |k| ev[k] = opts[k].to_f if opts.key?(k) && opts[k].is_a?(Numeric) }
  __slides(opts, ev, bpm)
  return nil if ev.empty?
  node.ids.each { |id| __emit("c", node.name, ev.merge(id: id)) }
  nil
end

# ---- MIDI -------------------------------------------------------------------
# These go to the MIDI output in Settings, on time. With none set (and when
# rendering to a file) they make no sound and say nothing.

# __midi sends one message to each channel the call names: channel: may be
# a number, a list of them, or "*" for all sixteen (nil o: no channel).
def __midi(delay, o, status, d1 = nil, d2 = nil)
  chans = o.nil? ? [nil] : __midi_chs(o)
  chans.each do |ch|
    ev = { st: ch ? status | ch : status }
    ev[:d1] = d1 if d1
    ev[:d2] = d2 if d2
    __emit("m", "midi", ev, delay)
  end
  nil
end

def __midi_chs(o)
  c = o[:channel] || 1
  return (0..15).to_a if c == "*" || c == :* || c == :all
  Array(c.respond_to?(:to_a) ? c.to_a : c).map { |x| x.to_i.clamp(1, 16) - 1 }.uniq
end
def __midi7(v, d) = (v.nil? ? d : v).to_f.round.clamp(0, 127)

def midi_note_on(n, vel = 127, **o)
  nn = note(n) or return nil
  __midi(0, o, 0x90, nn.round.clamp(0, 127), __midi7(o[:velocity] || vel, 127))
end

def midi_note_off(n, vel = 64, **o)
  nn = note(n) or return nil
  __midi(0, o, 0x80, nn.round.clamp(0, 127), __midi7(vel, 64))
end

# midi plays a note on, then off after sustain: beats.
def midi(n, vel = nil, **o)
  nn = note(n) or return nil
  th = __need_thread("midi")
  nn = nn.round.clamp(0, 127)
  __midi(0, o, 0x90, nn, __midi7(o[:vel] || vel || o[:velocity], 127))
  __midi((o[:sustain] || 1).to_f * 60.0 / th.ctx[:bpm], o, 0x80, nn, 64)
end

def midi_cc(control, value = 0, **o) = __midi(0, o, 0xB0, __midi7(control, 0), __midi7(value, 0))
def midi_program_change(program, **o) = __midi(0, o, 0xC0, __midi7(program, 0))
def midi_channel_pressure(val, **o) = __midi(0, o, 0xD0, __midi7(val, 0))
def midi_poly_pressure(n, val = 0, **o) = (nn = note(n)) && __midi(0, o, 0xA0, nn.round.clamp(0, 127), __midi7(val, 0))

# midi_pitch_bend takes -1..1 (0 is centre) or a 14-bit number
def midi_pitch_bend(val = 0, **o)
  v = val.is_a?(Integer) && val.abs > 1 ? val : ((val.to_f.clamp(-1, 1) + 1) * 8191.5).round
  v = v.clamp(0, 16383)
  __midi(0, o, 0xE0, v & 0x7F, v >> 7)
end

def midi_all_notes_off(**o) = __midi(0, o, 0xB0, 123, 0)
def midi_sound_off(**o) = __midi(0, o, 0xB0, 120, 0)
def midi_clock_tick(**_o) = __midi(0, nil, 0xF8)
def midi_start(**_o) = __midi(0, nil, 0xFA)
def midi_continue(**_o) = __midi(0, nil, 0xFB)
def midi_stop(**_o) = __midi(0, nil, 0xFC)
%i[midi_raw midi_clock_beat midi_reset midi_devices midi_ports].each { |m| define_method(m) { |*_a, **_o| nil } }

# ---- OSC ------------------------------------------------------------------------
# osc sends an OSC message on time, as Sonic Pi does. The sandbox has no
# network: the message goes to susynth-sonicpi, which sends it at the moment the
# code reached. use_osc / with_osc say where to (Sonic Pi's default is
# localhost:4560).

def __osc_to(host, port)
  h = host.to_s.strip
  h = "localhost" if h.empty?
  p = port.to_i
  raise ArgumentError, "OSC port #{port.inspect} is not a port number" unless p.between?(1, 65535)
  raise ArgumentError, "OSC host #{host.inspect} is not a host name" unless h.match?(/\A[A-Za-z0-9.\-:\[\]]+\z/)
  [h, p]
end

def __osc_arg(a)
  case a
  when Integer then "i:#{a.clamp(-2**31, 2**31 - 1)}"
  when Float then "f:#{a}"
  when true then "T:"
  when false then "F:"
  when nil then "N:"
  when Symbol, String then "s:#{a.to_s.tr("\t\n", "  ")}"
  else
    a.respond_to?(:to_f) ? "f:#{a.to_f}" : "s:#{a.to_s.tr("\t\n", "  ")}"
  end
end

def __osc_send(host, port, path, args)
  th = __need_thread("osc")
  path = path.to_s
  raise ArgumentError, "an OSC address starts with /, like \"/trigger/kick\"" unless path.start_with?("/")
  h, p = __osc_to(host, port)
  return nil if __silent?(th)
  # the caller's caller is nearly always the code itself: one frame first
  l = caller_locations(2, 1)&.first
  line = l && l.path == "buffer" ? l.lineno : __buffer_line(caller_locations(2, 12))
  __send("osc", format("%.6f", th.time), __tname(th), line, h, p, path, *args.map { |a| __osc_arg(a) })
  nil
end

def use_osc(host, port = 4560, &blk)
  raise ArgumentError, "use_osc does not take a block, use with_osc" if blk
  __top_set(:osc, __osc_to(host, port))
end

def with_osc(host, port = 4560, &blk) = __with(:osc, __osc_to(host, port), &blk)
def current_osc = (__ctx[:osc] || ["localhost", 4560]).dup

def osc(path, *args)
  h, p = __ctx[:osc] || ["localhost", 4560]
  __osc_send(h, p, path, args)
end

def osc_send(host, port, path, *args) = __osc_send(host, port, path, args)

# Incoming OSC and MIDI become cues, as in Sonic Pi: susynth-sonicpi hands each one
# over with the time it should be heard, and it wakes the threads that sync
# on its path, also by pattern (sync "/osc*/trigger/kick"). get reads the
# last value of a path the same way.

def __pattern?(name) = name.to_s.match?(/[*?]/)

def __pattern_match?(pat, name)
  return pat.to_s == name.to_s unless __pattern?(pat)
  re = Regexp.new("\\A" + Regexp.escape(pat.to_s).gsub("\\*", "[^/]*").gsub("\\?", "[^/]") + "\\z")
  re.match?(name.to_s)
end

def __ext_cue(path, t, val)
  path = path.to_s
  # the section keys: /susynth/section/<name>/<end|bar>/<hold|go>
  if path.start_with?("/susynth/section/")
    _, _, _, name, at, hold = path.split("/")
    begin
      if name == "hold" # hold or let go of the section playing
        if (s = $__song)
          s[:hold] = !s[:hold]
          s[:goto] = nil
          __song_tell
        end
      else
        goto_section(name, at: at || "end", hold: hold == "hold")
      end
    rescue ArgumentError => e
      __send("log", e.message, "warn")
    end
    return
  end
  $__store.delete(path)
  $__store[path] = val
  key = [$__deck, path.to_sym]
  $__last_cue[key] = [t, val]
  hist = $__cue_hist[key]
  hist << [t, val]
  hist.shift while hist.size > 256 || (hist.size > 1 && hist.first[0] < t - 120)
  $__waiting.keys.each do |k|
    next unless k[0] == $__deck && __pattern_match?(k[1], path)
    keep = []
    $__waiting[k].each do |w|
      if t >= w.wait_from && w.alive
        w.time = t
        w.cue_val = val
        $__run << w
      else
        keep << w
      end
    end
    keep.empty? ? $__waiting.delete(k) : ($__waiting[k] = keep)
  end
  __send("cue", path) if $__cue_log
  nil
end

def __decode_args(f)
  f.map do |a|
    t, v = a.split(":", 2)
    case t
    when "i" then v.to_i
    when "f" then v.to_f
    when "T" then true
    when "F" then false
    when "N" then nil
    else v.to_s
    end
  end
end

%i[use_debug use_arg_checks use_timing_guarantees use_real_time use_sched_ahead_time
   set_sched_ahead_time! use_midi_defaults set_audio_latency!
   set_cent_tuning! use_tuning use_cent_tuning].each do |m|
  define_method(m) { |*_a, **_o| nil }
end

def use_cue_logging(on = true, &blk)
  return ($__cue_log = !!on) && nil unless blk
  old = $__cue_log
  $__cue_log = !!on
  begin
    blk.call
  ensure
    $__cue_log = old
  end
  nil
end

def set(k, v) = ($__store[k] = v) && nil
def get(k = nil)
  return $__store if k.nil?
  return $__store[k] unless __pattern?(k)
  hit = $__store.keys.reverse.find { |key| __pattern_match?(k, key) }
  hit.nil? ? nil : $__store[hit]
end

def define(name, &blk)
  raise ArgumentError, "define needs a name and a do ... end block" unless blk
  Object.send(:define_method, name.to_sym, &blk)
  Object.send(:private, name.to_sym)
  nil
end

def puts(*a)
  return nil if __silent?($__cur)
  __send("log", a.map(&:to_s).join(" "))
  nil
end

def print(*a) = puts(*a)

def p(*a)
  __send("log", a.map(&:inspect).join(" ")) unless __silent?($__cur)
  a.size <= 1 ? a.first : a
end

# ---- the rest of Sonic Pi's language ---------------------------------------------
#
# Sonic Pi adds a few methods to Ruby's own classes, and has many functions
# that only matter with its own app (MIDI devices, recording, Ableton Link).
# Those run here as harmless no-ops, so code written for Sonic Pi carries on.

class String
  def ring = Ring.new(chars)
  def tick(*a, **o) = ring.tick(*a, **o)
  def look(*a, **o) = ring.look(*a, **o)
end

class Symbol
  def ring = to_s.ring
  def +(o) = rest? ? self : note(self) + (o.is_a?(Symbol) ? note(o) : o)
  def -(o) = rest? ? self : note(self) - (o.is_a?(Symbol) ? note(o) : o)
  def to_f = rest? ? 0.0 : note(self).to_f
  def to_i = to_f.to_i
  def rest? = self == :r || self == :rest
end

class NilClass
  def +(_o) = nil
  def -(_o) = nil
end

class Float
  def times(&blk)
    return to_enum(:times) unless blk
    to_i.times { |i| blk.call(i.to_f) }
    self
  end
end

class Numeric
  # Sonic Pi's max and min bound a number; Ruby has no Numeric#max.
  def max(o) = self <= o ? self : o
  def min(o) = self >= o ? self : o
end

class Array
  def pick(n = nil, *opts)
    n, opts = nil, [n] unless n.nil? || n.is_a?(Numeric)
    skip = opts.first.is_a?(Hash) ? opts.first[:skip].to_i : 0
    skip.times { choose }
    Array.new((n || 1).to_i) { choose }
  end
  # inside running code, shuffle and sample use the thread's own random
  # numbers, so every run of the same code sounds the same
  alias_method :__orig_shuffle, :shuffle
  alias_method :__orig_sample, :sample
  def shuffle(*a, **o) = $__cur && a.empty? && o.empty? ? __ctx[:rng].shuffle(self) : __orig_shuffle(*a, **o)
  def sample(*a, **o) = $__cur && a.empty? && o.empty? ? self[__ctx[:rng].rand!(size).to_i] : __orig_sample(*a, **o)
end

class Ring
  def ramp = Ramp.new(to_a)
  def pick(n = nil, *opts) = Ring.new(to_a.pick(n, *opts))
  def notes = Ring.new(to_a.map { |x| note(x) })
end

# A ramp is a ring that stops at its last value instead of wrapping round.
class Ramp < Ring
  def [](i, len = nil)
    return super if len || i.is_a?(Range)
    a = to_a
    a.empty? ? nil : a[i.to_i.clamp(0, a.size - 1)]
  end
end

def ramp(*a) = Ramp.new(a)
def vector(*a) = a.freeze
def map(*a, **kw) = (a.first.is_a?(Hash) ? a.first : {}).merge(kw)
def rest?(n) = n.nil? || n == :r || n == :rest
def inc(n) = n + 1
def dec(n) = n - 1
def doubles(start, num) = Ring.new(Array.new(num.to_i) { |i| start * 2**i })
def halves(start, num) = Ring.new(Array.new(num.to_i) { |i| start / 2.0**i })
def octs(start, num_octaves = 1) = Ring.new(Array.new(num_octaves.to_i) { |i| note(start) + 12 * i })
def note_range(low, high, pitches: nil, **_o)
  lo, hi = note(low), note(high)
  lo, hi = hi, lo if lo > hi
  pcs = pitches && pitches.to_a.map { |x| note(x) % 12 }
  Ring.new((lo.ceil..hi.floor).select { |x| pcs.nil? || pcs.include?(x % 12) })
end
def math_scale(v, lo, hi, nlo, nhi) = nlo + (v - lo).to_f * (nhi - nlo) / (hi - lo)
def pitch_to_ratio(m) = 2.0**(m.to_f / 12)
def ratio_to_pitch(r) = 12 * Math.log2(r.to_f)
def rdist(width, centre = 0, **_o) = centre + rrand(-width, width)
def rand_back(n = 1) = (__ctx[:rng].idx -= n) && __ctx[:rng].peek
def rand_i_look(*a) = (r = rand_i(*a)) && rand_back && r
def tuplets(list, **_o) = Ring.new(list.to_a)

# time_warp plays its block a little earlier or later (in beats) without
# moving the thread's own time.
def time_warp(times = 0, params = nil, &blk)
  raise ArgumentError, "time_warp needs a do ... end block" unless blk
  th = __need_thread("time_warp")
  had = params
  times = [times] if times.is_a?(Numeric)
  params ||= times
  ps = params.to_a
  base, old = th.time, th.ctx[:warp]
  th.ctx[:warp] = true
  times.to_a.each_with_index do |d, i|
    th.time = base + d.to_f * 60.0 / th.ctx[:bpm] / th.ctx[:density]
    case blk.arity
    when 0 then blk.call
    when 1 then blk.call(ps[i % ps.size])
    else blk.call(d, had ? ps[i % ps.size] : i)
    end
    th.time = base
  end
  nil
ensure
  if th
    th.time = base
    th.ctx[:warp] = old
  end
end

def with_swing(shift = 0.1, pulse = 4, tick: :swing, offset: 0, **_o, &blk)
  raise ArgumentError, "with_swing needs a do ... end block" unless blk
  if ((tick_counter_advance(tick) + offset.to_i) % pulse.to_i).zero?
    time_warp(shift, &blk)
  else
    blk.call
  end
end

def use_bpm_mul(m) = use_bpm(__ctx[:bpm] * m.to_f)
def with_bpm_mul(m, &blk) = with_bpm(__ctx[:bpm] * m.to_f, &blk)
def __sample_bpm(name, beats) = (d = __sample_seconds(name)) ? beats.to_f * 60.0 / d : current_bpm
def use_sample_bpm(name, num_beats: 1, **_o) = use_bpm(__sample_bpm(name, num_beats))
def with_sample_bpm(name, num_beats: 1, **_o, &blk) = with_bpm(__sample_bpm(name, num_beats), &blk)
def with_merged_sample_defaults(**o, &blk) = __with(:smpdef, __ctx[:smpdef].merge(o), &blk)
def current_octave = __ctx[:octave]
def current_synth_defaults = __ctx[:sdef]
def current_sample_defaults = __ctx[:smpdef]
def current_beat_duration = 60.0 / current_bpm
def current_bpm_mode = __ctx[:link] ? :link : :normal
def current_random_seed = __ctx[:rng].idx + __ctx[:rng].seed
def current_random_source = __ctx[:rng].src
def current_sched_ahead_time = 0.5
def current_time = Time.at(0) + ($__cur ? $__cur.time : 0)
def current_debug = false
def current_arg_checks = false
def current_cent_tuning = 0
def current_volume = 1
def current_drive = 0
def current_midi_defaults = {}
def current_track = nil
def version = "5.1.0"
def status = {}
def block_slept? = !!($__cur && $__cur.slept)

def block_duration(&blk)
  th = __need_thread("block_duration")
  t0 = th.time
  blk.call
  (th.time - t0) * th.ctx[:bpm] / 60.0
end

# defonce runs its block the first time only and keeps the answer.
$__defonce = {}
def defonce(name, override: false, &blk)
  key = name.to_sym
  $__defonce[key] = blk.call if override || !$__defonce.key?(key)
  val = $__defonce[key]
  Object.send(:define_method, key) { |*_a| val }
  Object.send(:private, key)
  nil
end
def ndefine(name, &blk) = define(name, &blk)

def comment(*_a) = nil
def uncomment(*_a, &blk) = blk&.call

RANDOM_SOURCES = %w[white pink light_pink dark_pink perlin].freeze
def __random_source(t)
  return t.to_sym if RANDOM_SOURCES.include?(t.to_s)
  raise ArgumentError, "invalid noise type '#{t}' - please use one of :white, :pink, :light_pink, :dark_pink or :perlin instead"
end
def use_random_source(t) = (__ctx[:rng].src = __random_source(t)) && nil
def with_random_source(t, &blk)
  r = __ctx[:rng]
  old = r.src
  r.src = __random_source(t)
  blk.call
ensure
  r.src = old if r
end

def kill(node = nil, **_o)
  return __kill_named(node) if node.is_a?(Symbol) || node.is_a?(String)
  return nil unless node.is_a?(SusynthNode) && $__cur
  node.ids.each { |id| __emit("c", node.name, { id: id, kill: 1 }.merge(node.respond_to?(:unit?) && node.unit? ? { fx: 1 } : {})) }
  nil
end

# track_level, track_filter and track_mute do in code what the live keys do
# to a track (Alt+- and =, Alt+, and ., Alt+u), at the time the code reaches.
# They are susynth-sonicpi's own (Sonic Pi has no track mixer); Alt+w writes the
# moves played live as code that uses them.
def __track_ctl(name, op, v)
  n = name.to_s.sub(/\A:/, "")
  raise ArgumentError, "a track control needs a live_loop or thread name" if n.empty?
  __emit("t", n, { op => v.to_f })
  nil
end
# __glide takes a control to a value: at once, or, with over (in beats),
# in small steps from where it was last put. It is how over: and the
# mixer's *_slide: work, and what Alt+w writes for a knob that was swept.
$__glide_from = {}
def __glide(key, to, over, &set)
  from = $__glide_from[key]
  $__glide_from[key] = to
  raise ArgumentError, "over: is a time in beats, not #{over.inspect}" unless over.nil? || over.is_a?(Numeric)
  if over.nil? || over <= 0 || from.nil? || from == to
    set.call(to)
    return nil
  end
  steps = (over * 8).ceil.clamp(1, 512)
  in_thread do
    steps.times do |i|
      sleep over.to_f / steps
      set.call(from + (to - from) * (i + 1).to_f / steps)
    end
  end
  nil
end

# track_level "drums", 0.5 sets a loop's fader; over: 4 glides there in 4
# beats from where it was last set.
def track_level(name, level, over: nil)
  __glide([:level, name.to_s], level.to_f.clamp(0.0, 1.5), over) { |v| __track_ctl(name, :level, v) }
end

def track_filter(name, hz, over: nil)
  __glide([:filter, name.to_s], [hz.to_f, 0.0].max, over) { |v| __track_ctl(name, :filter, v) }
end
def track_mute(name, on = true) = __track_ctl(name, :mute, on ? 1 : 0)

# Plug-ins: third-party instruments (CLAP) played from code. They are
# susynth-sonicpi's own words; Sonic Pi does not host plug-ins.
#
#   use_plugin "Surge XT"        # play and synth-less notes now go to it
#   play :e3, sustain: 2, vel: 0.9
#   plugin_set "Cutoff", 0.4     # a control, by the name the plug-in gives it
#   play 60, cutoff: 0.4         # the same, as the note starts
#   with_plugin "Dexed" do ... end
#   use_plugin nil               # back to the built-in synths
#
# A note is held for its attack + decay + sustain + release (1 beat when
# none is given) and then let go; how it fades after that is the plug-in's
# own business. vel: is how hard the key is struck (0 to 1, 0.8 unless
# said), amp: how loud the plug-in sits in the mix. synth :name still
# plays a built-in synth. A plug-in that is not installed, or will not
# load, is played by a built-in synth so the set carries on.
PLUGIN_NOTE_OPTS = %i[note amp vel velocity attack decay sustain release on synth pan].freeze

def __plugin_name(n)
  return nil if n.nil? || n == false || n.to_s == "none"
  s = n.to_s.strip
  raise ArgumentError, "a plug-in is asked for by name, like use_plugin \"Surge XT\"" if s.empty?
  s
end

def __plugin_key(k) = k.to_s.downcase.gsub(/[^a-z0-9]/, "")

def __plugin_want(name, preset = nil)
  return unless name
  unless __cap?(:plugins)
    __warn_once("noplug", "plug-ins can't run here (the susynth-sonicpi-plughost helper is missing, or this system isn't supported yet); the built-in synth plays instead")
    return
  end
  if preset
    raise ArgumentError, "preset: is a preset's name or the path of a preset file, like preset: \"Bright Pad\" or preset: \"~/sounds/keys.vstpreset\"" unless preset.is_a?(String) && !preset.strip.empty?
    name = "#{name}\x1f#{preset.strip.tr("\x1f", " ")}"
  end
  __emit("gu", name, {})
end

# __sidechain_name is the loop a sidechain: names.
def __sidechain_name(sc)
  n = sc.to_s.sub(/\A:/, "")
  raise ArgumentError, "sidechain: is the name of a live_loop to listen to, like sidechain: :kick" if n.empty? || !(sc.is_a?(Symbol) || sc.is_a?(String))
  n.tr("\x1f,\t\n", "    ")
end

# ---- send buses ---------------------------------------------------------------
# A bus is an effect that stays, which any number of loops send a share of
# their sound to: one reverb for the whole band, rather than one each.
#
#   bus :space, :reverb, room: 0.9          # a built-in effect
#   bus :hall, plugin: "Dragonfly Hall Reverb", decay: 3
#
#   live_loop :drums do
#     send :space, 0.3                       # 30% of what follows also goes to :space
#     sample :drum_snare_hard
#     sleep 1
#   end
#
# The bus plays only the effect's sound (mix: 1), at amp: (1), straight to
# the master; the loop's own sound is untouched. send :space, 0 stops
# sending, and with a block the send lasts for the block. What is sent is
# the note as its loop's fader leaves it (a muted loop sends nothing),
# before any with_fx around it. Stop ends the buses; running the set makes
# them again. bus and send are susynth-sonicpi's own.
$__buses = {}
def bus(name, fx = nil, plugin: nil, preset: nil, sidechain: nil, **opts)
  key = name.to_s.sub(/\A:/, "")
  raise ArgumentError, "bus needs a name, like bus :space, :reverb" if key.empty?
  b = $__buses[key]
  if plugin
    n = __plugin_name(plugin)
    unless __cap?(:plugins)
      __warn_once("noplug", "plug-ins can't run here (the susynth-sonicpi-plughost helper is missing, or this system isn't supported yet); the built-in synth plays instead")
      # the bus is there, so send to it works; with no effect in it, what
      # is sent to it is not heard, as with a plug-in that is missing
      $__buses[key] ||= { id: __node_id, fx: "plugin:#{n}" }
      return key.to_sym
    end
    __emit("gf", preset ? "#{n}\x1f#{preset.to_s.strip}" : n, {})
    fxname = "plugin:#{n}"
  elsif fx
    fxname = fx.to_s.sub(/\A:/, "").sub(/\Afx_/, "")
    raise ArgumentError, "bus :#{key}: there is no effect :#{fxname} (see the Sounds page for the effects)" unless $__fxunits.include?(fxname)
  elsif b
    fxname = b[:fx]
  else
    raise ArgumentError, "bus :#{key} needs an effect the first time: bus :#{key}, :reverb or bus :#{key}, plugin: \"name\""
  end
  if b && b[:fx] != fxname # another effect under the same name: the old one goes
    __fx_emit("c", b[:fx], { id: b[:id], fx: 1, kill: 1 })
    b = nil
  end
  b ||= $__buses[key] = { id: __node_id, fx: fxname }
  num = {}
  opts.each do |k, v|
    v = v ? 1 : 0 if v == true || v == false
    raise ArgumentError, "bus :#{key}'s #{k}: is a number, not #{v.inspect}" unless v.is_a?(Numeric)
    num[plugin && !PLUGIN_FX_OPTS.include?(k.to_sym) ? :"q_#{__plugin_key(k)}" : k.to_sym] = v.to_f
  end
  sent = fxname
  if sidechain
    if fxname == "compressor" || plugin
      sent = "#{fxname}\x1f#{__sidechain_name(sidechain)}"
    else
      __warn_once("scb#{fxname}", "sidechain: is for a :compressor bus or a plug-in with a sidechain input; :#{fxname} takes no notice of it")
    end
  end
  __fx_emit("fb", sent, { id: b[:id], bpm: __ctx[:bpm].to_f }.merge(num))
  key.to_sym
end

def __bus_send(key, level, &blk)
  raise ArgumentError, "send's level is 0 or more (1 sends all of it), not #{level}" if level.negative?
  c = __ctx
  was = c[:sends]
  now = (was || {}).dup
  level.zero? ? now.delete(key) : now[key] = level
  c[:sends] = now
  return nil unless blk
  begin
    blk.call
  ensure
    c[:sends] = was
  end
end

# __sends adds the thread's sends to a note's event: sd<bus id> = level.
def __sends(ev, c)
  s = c[:sends]
  return if s.nil? || s.empty?
  s.each do |key, level|
    b = $__buses[key]
    ev[:"sd#{b[:id]}"] = level if b
  end
end

# send is also Ruby's own word for calling a method by name, on every
# object. Only this one, on the top-level object code runs in, is changed,
# and only for a bus: anything else is Ruby's send as ever.
class << self
  def send(*a, **kw, &blk)
    name = a[0]
    if a.size.between?(1, 2) && kw.empty? && (name.is_a?(Symbol) || name.is_a?(String)) && (a[1].nil? || a[1].is_a?(Numeric))
      key = name.to_s
      return __bus_send(key, (a[1] || 1.0).to_f, &blk) if $__buses.key?(key)
      unless respond_to?(key, true)
        raise ArgumentError, "send :#{key}: there is no bus :#{key} yet; make it first, with bus :#{key}, :reverb"
      end
    end
    __send__(*a, **kw, &blk)
  end
end

# with_plugin_fx "Dragonfly Hall Reverb", mix: 0.4 do ... end puts the
# block's sound through an effect plug-in, as with_fx does through a
# built-in effect. mix:, amp:, pre_amp: and pre_mix: are the unit's, as on
# with_fx; kill_delay: is how many seconds its tail rings on (4); preset:
# loads one of its presets; anything else sets the plug-in's control of
# that name (decay: 3, "Dry Level": 0). plugin_set changes them later.
# A plug-in is one effect however many blocks use it: a live_loop that
# opens it on every pass keeps feeding the same reverb.
PLUGIN_FX_OPTS = %i[mix amp pre_amp pre_mix kill_delay].freeze
def with_plugin_fx(name, preset: nil, **opts, &blk)
  raise ArgumentError, "with_plugin_fx needs a block" unless blk
  n = __plugin_name(name)
  raise ArgumentError, "with_plugin_fx needs a plug-in's name, like with_plugin_fx \"Dragonfly Hall Reverb\" do ... end" unless n
  unless __cap?(:plugins)
    __warn_once("noplug", "plug-ins can't run here (the susynth-sonicpi-plughost helper is missing, or this system isn't supported yet); the built-in synth plays instead")
    return blk.call(SusynthNode.new(:fx, n, nil, [], opts))
  end
  wanted = n
  if preset
    raise ArgumentError, "preset: is a preset's name or the path of a preset file" unless preset.is_a?(String) && !preset.strip.empty?
    wanted = "#{n}\x1f#{preset.strip.tr("\x1f", " ")}"
  end
  __emit("gf", wanted, {})
  num = {}
  num[:sidechain] = opts.delete(:sidechain) if opts.key?(:sidechain)
  opts.each do |k, v|
    raise ArgumentError, "with_plugin_fx's #{k}: is a number, not #{v.inspect}" unless v.is_a?(Numeric)
    num[PLUGIN_FX_OPTS.include?(k.to_sym) ? k.to_sym : :"q_#{__plugin_key(k)}"] = v.to_f
  end
  __with_fx_unit("plugin:#{n}", 1, num, &blk)
end

# sfz: turns use_plugin sfz: "~/sounds/piano.sfz" into the sfizz plug-in
# playing that SFZ instrument. Each file gets a copy of sfizz of its own
# (named "sfizz#piano" here), so several can play at once.
def __plugin_sfz(name, preset, sfz)
  return [name, preset] unless sfz
  raise ArgumentError, "sfz: is the path of an SFZ file, like sfz: \"~/sounds/piano.sfz\"" unless sfz.is_a?(String) && !sfz.strip.empty?
  raise ArgumentError, "give sfz: or preset:, not both" if preset
  name = "sfizz" if name.nil?
  name = name.to_s
  name = "#{name}##{File.basename(sfz.strip, ".*")}" unless name.include?("#")
  [name, "sfz:#{sfz.strip}"]
end

# use_plugin "Surge XT", preset: "Bright Pad" also loads a preset: one the
# plug-in lists (susynth-sonicpi plugins "Surge XT" shows them; part of a name will
# do) or a preset file (preset: "~/sounds/piano.vstpreset").
# use_plugin sfz: "~/sounds/piano.sfz" plays an SFZ instrument with sfizz.
# use_plugin "Dexed#2" is a second copy of Dexed, with a sound of its own.
def use_plugin(name = nil, preset: nil, sfz: nil, &blk)
  raise ArgumentError, "use_plugin does not take a block, use with_plugin" if blk
  name, preset = __plugin_sfz(name, preset, sfz)
  n = __plugin_name(name)
  __top_set(:plugin, n)
  __plugin_want(n, preset)
  n
end

def with_plugin(name = nil, preset: nil, sfz: nil, &blk)
  raise ArgumentError, "with_plugin needs a block" unless blk
  name, preset = __plugin_sfz(name, preset, sfz)
  n = __plugin_name(name)
  __plugin_want(n, preset)
  __with(:plugin, n, &blk)
end

def current_plugin = __ctx[:plugin]

# plugin_set "Cutoff", 0.4 changes a control of the current plug-in at the
# time the code has reached; plugin_set "Dexed", "Cutoff", 0.4 names the
# plug-in; plugin_set "Dexed", cutoff: 0.4, resonance: 0.2 changes several.
# Values are in the control's own range (susynth-sonicpi plugins "Dexed" lists
# them); one past the range is held at its edge.
def plugin_set(*a, **kw)
  sets = {}
  name = nil
  case a.length
  when 3 then name, k, v = a
              sets[k] = v
  when 2 then k, v = a
              sets[k] = v
  when 1 then name = a[0]
  when 0 then nil
  else raise ArgumentError, "plugin_set takes a plug-in, a control and a value"
  end
  over = kw.delete(:over) # glide there over this many beats
  sets.merge!(kw)
  name = __plugin_name(name) || __ctx[:plugin]
  raise ArgumentError, "plugin_set needs a plug-in: plugin_set \"Surge XT\", \"Cutoff\", 0.4, or use_plugin first" unless name
  raise ArgumentError, "plugin_set needs a control and a value" if sets.empty?
  sets.each { |k2, v2| raise ArgumentError, "plugin_set: #{k2} needs a number, not #{v2.inspect}" unless v2.is_a?(Numeric) }
  return nil unless __cap?(:plugins)
  if over
    sets.each do |k2, v2|
      __glide([:plugin, name, __plugin_key(k2)], v2.to_f, over) { |v| __emit("gs", name, { :"q_#{__plugin_key(k2)}" => v }) }
    end
    return nil
  end
  sets.each { |k2, v2| $__glide_from[[:plugin, name, __plugin_key(k2)]] = v2.to_f }
  __emit("gs", name, sets.to_h { |k2, v2| [:"q_#{__plugin_key(k2)}", v2.to_f] })
  nil
end

def __plugin_play(pl, n, o, c)
  n = 52 if n == :__none
  nn = note(o.key?(:note) ? o[:note] : n)
  return nil if nn.nil?
  nn += c[:transpose] + c[:octave] * 12
  bpm = c[:bpm]
  env = %i[attack decay sustain release]
  held = env.any? { |k| o.key?(k) } ? env.sum { |k| __beats(o, k, bpm) || 0.0 } : 60.0 / bpm
  ev = { n: nn.to_f, amp: (o[:amp] || 1).to_f, s: held, r: 0.05,
         gv: (o[:vel] || o[:velocity] || 0.8).to_f.clamp(0.0, 1.0) }
  ev[:bus] = c[:bus] if c[:bus]
  __sends(ev, c)
  o.each do |k, v|
    next if PLUGIN_NOTE_OPTS.include?(k.to_sym) || !v.is_a?(Numeric)
    ev[:"q_#{__plugin_key(k)}"] = v.to_f
  end
  id = __node_id
  ev[:id] = id
  __emit("g", pl, ev)
  th = $__cur
  SusynthNode.new(:synth, pl, th && th.time + held, [id])
end

# live_audio :name plays live input until live_audio :name, :stop, as in
# Sonic Pi (stereo: true for both channels, input: 2 for the right one).
$__live_audio = {}
def live_audio(name, *args, **o)
  key = name.to_s.sub(/\A:/, "").to_sym
  if args.first.to_s == "stop"
    node = $__live_audio.delete(key)
    kill(node) if node
    return nil
  end
  return $__live_audio[key] if $__live_audio[key]&.live?
  syn = o.delete(:stereo) ? :sound_in_stereo : :sound_in
  $__live_audio[key] = synth(syn, sustain: 1_000_000, release: 0.05, **o)
end

# record_input :take, 4 records the next 4 beats of live input into a
# buffer called take, and gives the buffer back: sample :take plays it
# once those beats have passed, in time, because the recording starts as
# late as the input arrives (the delay Settings shows for Audio input).
# monitor: true lets the input be heard while it records, stereo: false
# records the left input on both sides. It is susynth-sonicpi's own word; in Sonic
# Pi the same is with_fx :record around a sound_in.
def record_input(name, beats = 4, monitor: false, stereo: true)
  raise ArgumentError, "record_input needs a name for the recording, like record_input :take, 4" if name.nil? || name.to_s.empty?
  raise ArgumentError, "record_input records for a number of beats above 0, not #{beats.inspect}" unless beats.is_a?(Numeric) && beats.positive?
  bpm = __ctx[:bpm]
  secs = beats * 60.0 / bpm
  b = buffer(name, secs)
  unless __cap?(:sound_in)
    __warn_once("recin", "record_input needs audio input: turn it on in Settings (the recording stays silent)")
    return b
  end
  late = __input_latency
  with_fx :level, amp: (monitor ? 1 : 0) do
    with_fx :record, buffer: b, skip: late do
      synth (stereo ? :sound_in_stereo : :sound_in), sustain: beats + late * bpm / 60.0, attack: 0, release: 0
    end
  end
  b
end

# __input_latency is how late live input reaches a recording, in seconds:
# the input's own delay and the output's, since what is played along to is
# heard that much late too. Go sends it with the capabilities.
def __input_latency
  e = $__caps.find { |c| c.start_with?("input_latency=") }
  e ? e.split("=", 2)[1].to_f : 0.0
end

def assert(arg, msg = nil) = arg ? true : raise("Assert failed#{msg ? ": #{msg}" : ''}")
def assert_not(arg, msg = nil) = assert(!arg, msg)
def assert_equal(a, b, msg = nil) = assert(a == b, msg || "#{a.inspect} isn't #{b.inspect}")
def assert_not_equal(a, b, msg = nil) = assert(a != b, msg || "#{a.inspect} is #{b.inspect}")
def assert_similar(a, b, msg = nil) = assert(a == b || (a.to_f - b.to_f).abs < 1e-5, msg)
def assert_error(cls = StandardError, msg = nil)
  yield
  raise "Assert failed: expected #{cls}#{msg ? ": #{msg}" : ''}"
rescue cls
  true
end

def run_code(code, **_o)
  code = code.to_s
  armed = __arm(code)
  run = $__cur&.run_id
  if armed.nil?
    # traced now (__eval_armed), and the rest of this run from the loop's
    # next pass
    $__traced_runs[run.to_i] = true if run
    code = __arm_spins(code)
  end
  __eval_armed(armed, code, "run_code", 1, run) && nil
end

%i[run_file eval_file load_buffer load_example load_synthdef load_synthdefs].each do |m|
  define_method(m) do |*_a, **_o|
    __warn_once("file#{m}", "#{m} can't read other files from inside susynth-sonicpi; it is skipped")
    nil
  end
end

def spark(*a) = puts(a.flatten.inspect)
def spark_graph(*a) = puts(a.flatten.inspect)

def sample_paths(*a) = Ring.new(a.flatten.map(&:to_s))
def sample_groups = Ring.new($__samples.map { |n| n.split("_").first }.uniq.map(&:to_sym))
def sample_loaded?(*_a) = true
def sample_info(*a) = { name: a.first, duration: __sample_seconds(a.first) }
def sample_buffer(*a) = a.first
# A buffer is a stereo recording a with_fx :record fills and sample plays.
class SusynthBuffer
  attr_reader :name, :id, :seconds
  def initialize(name, id, seconds)
    @name, @id, @seconds = name, id, seconds
  end
  def sample_name = "@rec#{@id}"
  def duration = @seconds
  def to_s = "(buffer #{@name} #{@seconds}s)"
  alias inspect to_s
end

$__buffers = {}
def buffer(name = nil, duration = 8, **_o)
  return name if name.is_a?(SusynthBuffer)
  secs = (duration || 8).to_f
  key = name.to_s
  b = $__buffers[key]
  return b if b && b.seconds == secs
  $__buffers[key] = SusynthBuffer.new(key, $__buffers.size + 1, secs)
end

def __buffer_of(v)
  case v
  when SusynthBuffer then v
  when Array, Ring then buffer(*v.to_a)
  when Symbol, String then buffer(v)
  when Numeric then $__buffers.values.find { |b| b.id == v.to_i }
  end
end

# MIDI, recording, Link audio and tracks need Sonic Pi's own
# app and devices; here they quietly do nothing.
def midi_pc(program, **o) = midi_program_change(program, **o)

%i[midi_local_control_off midi_local_control_on midi_mode midi_sysex
   recording_start recording_stop recording_save recording_delete
   link_audio live_track use_track
   track_control track_midi track_midi_all_notes_off track_midi_cc track_midi_note_off
   track_midi_note_on track_midi_pitch_bend].each do |m|
  define_method(m) do |*_a, **_o|
    __warn_once("io#{m}", "#{m} needs Sonic Pi's app or a device; it does nothing in susynth-sonicpi")
    nil
  end
end

# invert_chord moves the lowest note up an octave (shift > 0) or the highest
# down one (shift < 0), shift times.
def invert_chord(notes, shift)
  a = notes.to_a
  raise ArgumentError, "invert_chord needs a list of notes" if a.empty?
  shift = shift.to_i
  shift.abs.times do
    a = shift > 0 ? a.drop(1) + [a.first + 12] : [a.last - 12] + a.take(a.size - 1)
  end
  Ring.new(a)
end

# Sample packs are folders Sonic Pi looks sample names up in. susynth-sonicpi looks in
# the samples folder in Settings instead, so these carry on with a note.
%i[use_sample_pack use_sample_pack_as].each do |m|
  define_method(m) do |*_a, **_o|
    __warn_once("pack#{m}", "#{m} isn't in susynth-sonicpi; put the samples in the Settings samples folder")
    nil
  end
end
%i[with_sample_pack with_sample_pack_as].each do |m|
  define_method(m) do |*_a, **_o, &blk|
    __warn_once("pack#{m}", "#{m} isn't in susynth-sonicpi; put the samples in the Settings samples folder")
    blk&.call
  end
end
%i[use_timing_warnings use_external_synths use_midi_ports set_mixer_global_timewarp!].each do |m|
  define_method(m) { |*_a, **_o| nil }
end
# The master mixer (internal/engine/mixer.go): the same controls as Sonic
# Pi's. Volume is the fader after the limiter; drive pushes the mix into it.
$__mixer = { volume: 1.0, drive: 0.5 }

def __mixer_set(**kv)
  th = __need_thread("play")
  return if __silent?(th)
  # the caller's caller is nearly always the code itself: one frame first
  l = caller_locations(2, 1)&.first
  line = l && l.path == "buffer" ? l.lineno : __buffer_line(caller_locations(2, 12))
  s = __kv(kv)
  __send_ev(format("%.6f", th.time), __tname(th), line, "x", "mixer", s, th.run_id.to_i)
end

def set_volume!(vol, _now = false, _silent = false)
  vol = vol.to_f.clamp(0.0, 1.0)
  $__mixer[:volume] = vol
  __mixer_set(amp: vol)
  nil
end

def current_volume = $__mixer[:volume]

def set_drive!(amount, _now = false, _silent = false)
  amount = amount.to_f.clamp(0.0, 1.0)
  $__mixer[:drive] = amount
  __mixer_set(drive: amount)
  nil
end

def current_drive = $__mixer[:drive]

MIXER_KEYS = %i[pre_amp amp hpf lpf hpf_bypass lpf_bypass force_mono invert_stereo limiter_bypass].freeze

def set_mixer_control!(**opts)
  kv = {}
  slides = {}
  opts.each do |k, v|
    next unless MIXER_KEYS.include?(k)
    v = v ? 1 : 0 if v == true || v == false
    slide = opts[:"#{k}_slide"]
    if slide.is_a?(Numeric) && slide.positive? && $__glide_from.key?([:mixer, k])
      slides[k] = [v.to_f, slide]
    else
      $__glide_from[[:mixer, k]] = v.to_f
      kv[k] = v.to_f
    end
  end
  # amp_slide: 4 glides the master there over 4 beats, from where code last put it
  slides.each { |k, (v, slide)| __glide([:mixer, k], v, slide) { |x| __mixer_set(k => x) } }
  $__mixer[:volume] = kv[:amp].clamp(0.0, 1.0) if kv.key?(:amp)
  $__mixer[:drive] = Math.log([kv[:pre_amp], 1e-6].max / 0.25) / Math.log(16) if kv.key?(:pre_amp)
  __mixer_set(**kv) unless kv.empty?
  nil
end

def reset_mixer!
  $__mixer = { volume: 1.0, drive: 0.5 }
  __mixer_set(reset: 1)
  nil
end

def set_mixer_invert_stereo! = __mixer_set(invert_stereo: 1)
def set_mixer_standard_stereo! = __mixer_set(invert_stereo: 0, force_mono: 0)
def set_mixer_mono_mode! = __mixer_set(force_mono: 1)
def set_mixer_stereo_mode! = __mixer_set(force_mono: 0)
def with_timing_warnings(*_a, &blk) = blk&.call
def with_tempo(*a, **o, &blk) = with_bpm(*a, **o, &blk)

def midi_notes(*a) = Ring.new(a.map { |x| note(x) })
def midi_clock_sources = Ring.new([])
def tracks = Ring.new([])
def midi_sync(*_a, **_o) = nil

%i[reset clear set_control_delta! set_recording_bit_depth! use_arg_bpm_scaling
   use_midi_logging use_osc_logging use_merged_midi_defaults scsynth_info].each do |m|
  define_method(m) { |*_a, **_o| nil }
end

# with_* settings that only matter to Sonic Pi's app: the block runs as it is.
%i[with_arg_bpm_scaling with_arg_checks with_cent_tuning with_debug with_merged_midi_defaults
   with_midi_defaults with_midi_logging with_osc_logging with_real_time with_sched_ahead_time
   with_send with_timing_guarantees with_track with_tuning].each do |m|
  define_method(m) { |*_a, **_o, &blk| blk&.call }
end

def with_cue_logging(on = true, &blk) = use_cue_logging(on, &blk)

# ---- evaluation ---------------------------------------------------------------------

# Sonic Pi rewrites Lisp-style calls such as (ring 1, 2, 3) or
# (chord :e3, :minor) into ring(1, 2, 3) before running the code. The
# rewrite keeps every character's position, so line numbers stay right.
VEC_FNS = %w[bools chord chord_degree chord_invert doubles halves knit line midi_notes note_range octs
             ramp range ring sample_names sample_paths scale spread stretch tracks vector].freeze
STRING_OR_COMMENT = /'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|#[^\n]*/m

def __preparse(code)
  rb = String.new(code)
  masked = rb.gsub(STRING_OR_COMMENT) { |m| m.gsub(/[^\n]/, " ") }
  VEC_FNS.each do |fn|
    re = /\((\s*)#{fn}([,[:space:]]+)/
    pos = 0
    while (m = masked.match(re, pos))
      rep = " " + m[1] + fn + "(" + (" " * (m[2].size - 1))
      rb[m.begin(0)...m.end(0)] = rep
      masked[m.begin(0)...m.end(0)] = rep
      pos = m.end(0)
    end
  end
  rb
end

def __syntax_line(e)
  m = e.message.match(/buffer:(\d+)/)
  m ? m[1].to_i : 0
end

def __syntax_msg(e)
  msgs = e.message.lines.filter_map { |l| (m = l.match(/\^[~^]*\s+(\S.*)$/)) && m[1].strip }
  return "a do, if or def is missing its end" if msgs.any? { |m| m =~ /expected an? `end'|expected an? `end`|end-of-input/ }
  msgs.find { |m| m.include?("expected") } || msgs.first ||
    e.message.lines.first.to_s.sub(/\Abuffer:\d+:\s*/, "").strip
end

# __parse checks the whole buffer with Ruby's compiler (for good messages with
# line numbers), then returns its syntax tree.
def __parse(code)
  RubyVM::InstructionSequence.compile(code, "buffer", "buffer", 1)
  RubyVM::AbstractSyntaxTree.parse(code)
end

# first/last are 1-based inclusive lines chosen by the editor (so the highlight
# and the code that runs can't disagree). first <= 0 runs the whole buffer and
# resets top-level defaults, the way Sonic Pi's Run does.
def __run(id, first, last, at, swap, code)
  $__warned = {} # each run says once what it can't play
  code = __preparse(code)
  begin
    ast = __parse(code)
  rescue SyntaxError => e
    __send("err", __syntax_line(e), "", __syntax_msg(e))
    __send("ran", id, 0, 0)
    return
  end
  lines = code.lines
  full = first <= 0
  if full
    first, last = 1, lines.size
    $__main_ctx = __default_ctx
  end
  if last < first || lines.empty? || first > lines.size
    __send("ran", id, 0, 0)
    return
  end
  last = lines.size if last > lines.size
  slice = lines[(first - 1)..(last - 1)].join
  armed = __arm(slice, ast, first, last)
  if armed.nil?
    $__traced_runs[id.to_i] = true
    slice = __arm_spins(slice)
  end
  $__swap = swap
  th = __spawn(:run, :main, nil, at) do
    __send("bpm", 60.0, format("%.6f", at)) if full # until the code's own use_bpm
    __eval_armed(armed, slice, "buffer", first, id)
  end
  th.run_id = id.to_i
  __send("ran", id, first, last)
end

def __check(code)
  __parse(__preparse(code))
rescue SyntaxError => e
  __send("err", __syntax_line(e), "", __syntax_msg(e))
end

def __main
  while (line = $stdin.gets)
    cmd, *args = line.chomp.split("\t", -1)
    case cmd
    when "run"
      code = $stdin.read(args[5].to_i).to_s.force_encoding("UTF-8")
      __run(args[0], args[1].to_i, args[2].to_i, args[3].to_f, args[4] != "pass", code)
    when "chk"
      __check($stdin.read(args[0].to_i).to_s.force_encoding("UTF-8"))
    when "adv"
      __advance(args[0].to_f)
      # Ruby's collections so far, so a slow step can be told apart: Ruby
      # collecting its garbage, or Ruby waiting for a processor
      __send("gc", GC.count, GC.stat(:major_gc_count))
    when "stop"
      __stop_all
    when "deck"
      __new_deck
    when "stopold"
      __stop_old
    when "kill"
      __kill_named(args[0])
    when "syn"
      $__synths = args[0].to_s.split(",")
      $__synthset = $__synths.to_h { |n| [n, true] }
    when "cat"
      ents, beats, units = args[0].to_s.split("~", 3)
      $__nat = {}
      $__nnote = {}
      $__ndef = {}
      ents.to_s.split(",").each do |e|
        n, note, kv = e.split("|", 3)
        $__nat[n] = true
        $__nnote[n] = note.to_f unless note.to_s.empty?
        next if kv.to_s.empty?
        $__ndef[n] = kv.split(";").to_h { |p| k, v = p.split("=", 2); [k.to_sym, v.to_f] }
      end
      $__beatset = beats.to_s.split(",").to_h { |b| [b.to_sym, true] }
      $__fxunits = units.to_s.split(",")
      $__fxunitset = $__fxunits.to_h { |u| [u, true] }
    when "smp"
      # name or name=seconds (its length at rate 1)
      $__sdur = {}
      $__samples = args[0].to_s.split(",").map do |e|
        n, d = e.split("=", 2)
        $__sdur[n] = d.to_f if d
        n
      end
      $__sampleset = $__samples.to_h { |n| [n, true] }
    when "rnd"
      $__rstreams[args[0].to_sym] = $stdin.read(args[1].to_i).b
    when "cap"
      $__caps = args[0].to_s.split(",")
    when "grid"
      __grid_put(args[0].to_f, args[1].to_f, args[2].to_f)
    when "xcue"
      vals = __decode_args(args[2..] || [])
      __ext_cue(args[1], args[0].to_f, vals)
    when "ping"
      __send("pong", RUBY_VERSION, $__protocol)
    when "rest"
      # Go keeps a copy of Ruby as it is now, with nothing running, to start
      # the next Ruby from (snapshot.go), then calls __main again
      __flush
      return
    when "fibers"
      __send("fibers", ObjectSpace.each_object(Fiber).count(&:alive?))
    end
    __flush
  end
end

__main
