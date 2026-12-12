# Embedded Ruby

`ruby.wasm.gz` is CRuby 4.0.0 compiled to WebAssembly (WASI) by the
[ruby.wasm](https://github.com/ruby/ruby.wasm) project, gzip-compressed and
otherwise unchanged. It is the library build that ruby.wasm's npm packages
carry (`dist/ruby.wasm`, without the bundled standard library): susynth-sonicpi starts
it by calling its `ruby-init` and `rb-eval-string-protect` functions
(`internal/rubyvm/reactor.go`), and stands in for the JavaScript bridge it
imports with functions that are never called.

- Source: the npm package `@ruby/4.0-wasm-wasi` 2.10.1,
  https://registry.npmjs.org/@ruby/4.0-wasm-wasi/-/4.0-wasm-wasi-2.10.1.tgz
- sha256 of that archive: `48ba7538badb10f829c13be0f79e109c7ed14a1d29f45a42a5d384eef18dc2ce`
- sha256 of `package/dist/ruby.wasm` inside it (= `ruby.wasm.gz` uncompressed):
  `84504b924bbaa5745c8280d711a1f0597d6374969b5a324d7e53994f32a94d32`

Why this build: the earlier one (ruby.wasm 2.7.1, CRuby 3.4.1, and every
ruby.wasm 3.4 build since, which stay on 3.4.1) has the WASI setjmp bugs fixed
in Ruby by https://github.com/ruby/ruby/pull/12995: leaving a block early
through C left about 24 KB behind, and a fiber that raised several hundred
exceptions ended Ruby with "stack level too deep". CRuby 4.0 has the fix.

Ruby is distributed under the Ruby licence or the 2-clause BSD licence
(`ruby-COPYING`, `ruby-BSDL`). Some files inside Ruby have their own
notices; see https://github.com/ruby/ruby/blob/v4_0_0/LEGAL. ruby.wasm's build
tooling is MIT-licensed (`ruby.wasm-LICENSE`), and the third-party material in
the build (LibYAML, zlib, wasi-libc, OpenSSL, wasi-vfs) is listed with its
licences in `ruby.wasm-NOTICE`, as ruby.wasm ships it.

To refresh it: `npm pack @ruby/4.0-wasm-wasi@<version>`, then
`gzip -9 -c package/dist/ruby.wasm > internal/rubyvm/ruby.wasm.gz`, and update
the hashes above and `ruby.wasm-NOTICE`.
