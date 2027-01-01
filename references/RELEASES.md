# Release Highlights and Free Performance

What Go 1.22 -- 1.27 added, and the speedups that arrive without code changes. The
quick reference lives in [SKILL.md](../SKILL.md).

- [What each release added](#what-each-release-added)
- [Free performance](#free-performance)

---

## What each release added

- **1.22** per-iteration loop vars; `range` over int; `math/rand/v2`; `ServeMux` methods,
  `{param}`, `{path...}`, `{$}`; `slices.Concat`; `reflect.TypeFor`; `go/version`.
- **1.23** `iter` + range-over-func; `slices`/`maps` iterators; `unique`; GC-safe timers,
  no drain before `Reset`; `os.CopyFS`; `http.ParseCookie`.
- **1.24** generic type aliases; `weak`; `runtime.AddCleanup`; Swiss-table maps; `os.Root`;
  `b.Loop`, `t.Context`, `t.Chdir`; `slog.DiscardHandler`; `strings.Lines`/`SplitSeq`/
  `FieldsSeq`; `crypto/{sha3,hkdf,pbkdf2,mlkem}`; `rand.Text`; `NewGCMWithRandomNonce`;
  `omitzero`; `Server.Protocols`; tool directives; FIPS 140-3.
- **1.25** `synctest.Test`; container-aware `GOMAXPROCS`; `http.CrossOriginProtection`;
  `sync.WaitGroup.Go`; `trace.FlightRecorder`; `os.Root` write methods;
  `reflect.TypeAssert`; `t.Attr`/`t.Output`; `slog.GroupAttrs`; `io/fs.ReadLinkFS`.
- **1.26** `new(expr)`; `errors.AsType`; Green Tea GC on by default; `crypto/hpke`;
  reader-less crypto; `bytes.Buffer.Peek`; `reflect` type/value iterators;
  `slog.NewMultiHandler`; `t.ArtifactDir`; `go fix` modernizers; `ReverseProxy.Rewrite`.
- **1.27** generic methods; promoted-field literal keys; generalized function type
  inference; `uuid`; `encoding/json/v2` + `jsontext` GA; `crypto/mldsa`;
  `strings`/`bytes.CutLast`; `synctest.Sleep`; `httptest.NewTestServer`;
  `math/rand/v2 Rand.N`; `url.Clone`; `maphash.Hasher`; `big.Int.Divide`;
  goroutine-leak profile GA; Unicode 17.

---

## Free performance

Automatic -- do not hand-optimize around them.

- Maps: Swiss Tables since 1.24 (~30% faster; ~35% when pre-sized).
- `sync.Map`: hash-trie since 1.24 (~49% faster geomean).
- GC: Green Tea default since 1.26 (10--40% less GC overhead, more on Ice Lake / Zen 4+).
- cgo call overhead ~30% lower, `io.ReadAll` ~2x faster on ~half the memory, and
  `fmt.Errorf` matches `errors.New` for unformatted strings -- all since 1.26.
- Allocation: size-specialized malloc in 1.27 makes small (<80 B) allocations up to 30%
  cheaper, ~1% overall in allocation-heavy programs, for ~60 KB of binary size.
- `compress/flate` is faster in 1.27 -- and its **bytes changed**, so golden-file tests
  covering `gzip`, `zlib`, `zip` or `png` output may need regenerating. Same for
  `unicode`-dependent goldens (Unicode 15 -> 17).
