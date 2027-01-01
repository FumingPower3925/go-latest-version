---
name: go-latest-version
description: >
  Use when writing, reviewing or modifying Go code. Enforces modern Go 1.22-1.27 idioms and
  current stdlib APIs, gated on the go.mod version, and blocks deprecated patterns.
license: Apache-2.0
metadata:
  author: FumingPower3925
  version: "2.1.0"
  go-versions: "1.22, 1.23, 1.24, 1.25, 1.26, 1.27"
  tags: [go, golang, stdlib, idioms, deprecations]
---

# Modern Go Standards (1.22 -- 1.27)

## Purpose

Keep Go code current: modern language features, current standard library APIs, no deprecated
patterns, and correct version gating. Two rules govern everything below.

1. **The `go` line in `go.mod` is the floor.** Anything tagged `1.27` in the tables fails to
   compile under `go 1.26`. Read `go.mod` before reaching for a version-gated feature. With no
   `go.mod`, assume Go 1.27.
2. **A replacement in these tables is not optional.** The old form is what `go fix`, `go vet`
   and reviewers flag -- not a matter of taste.

## Prerequisites

A Go toolchain at least as new as the `go` line (`go version`). No network access, API keys
or scripts are needed.

Deeper examples: [MODERN-PATTERNS.md](references/MODERN-PATTERNS.md).
Removals, GODEBUG, platforms: [DEPRECATED.md](references/DEPRECATED.md).
Release highlights, free performance: [RELEASES.md](references/RELEASES.md).

---

## Instructions

The non-negotiables:

1. Never use a deprecated API when a modern replacement exists.
2. `for i := range n`, never `for i := 0; i < n; i++`. (1.22)
3. Delete every `v := v` loop-capture hack; loop vars are per-iteration. (1.22)
4. `math/rand/v2`, never `math/rand`. (1.22)
5. Model sequences as `iter.Seq` / `iter.Seq2`, not callback APIs. (1.23)
6. Any path derived from untrusted input goes through `os.Root`. (1.24)
7. `for b.Loop()`, never `for range b.N`. (1.24)
8. `t.Context()` / `t.Chdir()` in tests; never hand-roll either. (1.24)
9. `omitzero`, not `omitempty`, on struct and `time.Time` fields. (1.24)
10. `runtime.AddCleanup`, never `runtime.SetFinalizer`. (1.24)
11. `crypto/rand.Text()` for tokens; never a hand-written generator. (1.24)
12. `wg.Go(f)`, never `wg.Add(1)` + `defer wg.Done()`. (1.25)
13. Concurrency tests use `testing/synctest`; never `time.Sleep` to "let it settle". (1.25)
14. `errors.AsType[T](err)`, never `errors.As(err, &target)`. (1.26)
15. `new(expr)` for inline pointers; no one-shot temporaries. (1.26)
16. Pass `nil` for every crypto `rand io.Reader` parameter. (1.26)
17. Stdlib `uuid`, never `github.com/google/uuid` or friends. (1.27)
18. `encoding/json/v2` for new code; `encoding/json` only for existing wire formats. (1.27)
19. Run `go fix ./...` before calling a change done. (1.26)
20. Target Go 1.27; only 1.26 and 1.27 still receive security fixes.

---

## Replace old with new

### Language and syntax

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| `for i := 0; i < n; i++` | `for i := range n` | 1.22 |
| `v := v` inside a loop body | Delete it | 1.22 |
| `interface{}` | `any` | 1.18 |
| `if a > b { m = a } else { m = b }` | `max(a, b)` / `min(a, b)` | 1.21 |
| `p := 42; foo(&p)` | `foo(new(42))` | 1.26 |
| Package-level generic helper tied to one type | Generic **method** on that type | 1.27 |
| `T{Embedded: E{Field: v}}` | `T{Field: v}` (promoted field key) | 1.27 |
| `cmp.Compare[int]` in a func-typed position | `cmp.Compare` (inferred) | 1.27 |

### Iteration

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| Callback-style `Each(func(v T) bool)` | `iter.Seq[V]` / `iter.Seq2[K, V]` | 1.23 |
| `x.Len()` / `x.At(i)` index loops | The type's `All()` iterator | 1.23 |
| `for i := len(s)-1; i >= 0; i--` | `for i, v := range slices.Backward(s)` | 1.23 |
| Manual `for k, v := range src { dst[k] = v }` | `maps.Copy` / `Clone` / `Insert` / `Collect` | 1.23 |
| `sort.Slice(s, less)` | `slices.SortFunc(s, cmp)` / `slices.Sort(s)` | 1.21 |
| Manual "does it contain" loop | `slices.Contains` / `ContainsFunc` | 1.21 |
| `for _, x := range strings.Split(s, ",")` | `for x := range strings.SplitSeq(s, ",")` | 1.24 |
| `for _, w := range strings.Fields(s)` | `for w := range strings.FieldsSeq(s)` | 1.24 |
| `bufio.Scanner` just to split a string | `for line := range strings.Lines(s)` | 1.24 |

### Strings and bytes

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| `HasPrefix` + `TrimPrefix` | `strings.CutPrefix` (and `CutSuffix`) | 1.20 |
| `Index` + manual slicing | `strings.Cut` | 1.18 |
| `LastIndex` + manual slicing | `strings.CutLast` / `bytes.CutLast` | 1.27 |
| `s += x` in a loop | `strings.Builder` | 1.10 |
| `fmt.Sprintf("%s:%d", host, port)` for dialing | `net.JoinHostPort(host, port)` -- IPv6-safe | -- |

### Errors

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| `var t *T; errors.As(err, &t)` | `t, ok := errors.AsType[*T](err)` | 1.26 |
| `github.com/pkg/errors` wrapping | `fmt.Errorf("...: %w", err)` | 1.13 |
| `go-multierror` / manual joins | `errors.Join(errs...)` | 1.20 |
| Avoiding `fmt.Errorf` on perf grounds | Use it; it now matches `errors.New` | 1.26 |

### Concurrency and runtime

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| `wg.Add(1); go func(){ defer wg.Done(); f() }()` | `wg.Go(f)` | 1.25 |
| `var n int64; atomic.AddInt64(&n, 1)` | `var n atomic.Int64; n.Add(1)` | 1.19 |
| `runtime.SetFinalizer` | `runtime.AddCleanup` | 1.24 |
| Map-based string dedup | `unique.Make(s)` | 1.23 |
| Hand-rolled expiring cache | `weak.Pointer[T]` + `runtime.AddCleanup` | 1.24 |
| Drain a timer channel before `Reset` | `t.Stop(); t.Reset(d)` -- no drain | 1.23 |
| Avoiding `time.After` in loops | Safe; unreferenced timers are collected | 1.23 |
| Manual `GOMAXPROCS` from cgroup limits | Automatic; `runtime.SetDefaultGOMAXPROCS()` to override | 1.25 |
| `unsafe.Pointer(uintptr(p) + uintptr(n))` | `unsafe.Add(p, n)` | 1.17 |

### Testing

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| `for range b.N` (+ `ResetTimer`, + sink var) | `for b.Loop()` | 1.24 |
| `context.WithCancel` in a test | `t.Context()` | 1.24 |
| Save/restore working directory | `t.Chdir(dir)` | 1.24 |
| `time.Sleep` to sequence goroutines | `synctest.Test` + `synctest.Wait` | 1.25 |
| `time.Sleep` inside a bubble | `synctest.Sleep(d)` (sleep **and** wait) | 1.27 |
| `synctest.Run` | `synctest.Test` | 1.25 |
| `httptest.NewServer` in a synctest bubble | `httptest.NewTestServer(t, h)` (in-memory net) | 1.27 |
| `defer srv.Close()` on a test server | Nothing; `NewTestServer` registers cleanup | 1.27 |
| Seeding crypto by hand for determinism | `cryptotest.SetGlobalRandom(t, seed)` | 1.26 |
| Writing debug output to `t.TempDir()` | `t.ArtifactDir()` | 1.26 |

### HTTP and net

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| Third-party router for methods/params | `mux.HandleFunc("GET /items/{id}", h)` + `r.PathValue` | 1.22 |
| Custom CSRF middleware | `http.NewCrossOriginProtection()` | 1.25 |
| `io.Copy(io.Discard, resp.Body)` before `Close` | Just `Close`; it drains (<=256 KiB, <=50 ms) | 1.27 |
| `httputil.ReverseProxy.Director` | `ReverseProxy.Rewrite` | 1.26 |
| Manual HTTP/2 wiring | `Server.Protocols` / `Transport.Protocols` | 1.24 |
| Hand-parsing `Cookie` headers | `http.ParseCookie` / `ParseSetCookie` | 1.23 |
| Unbounded request header parsing | `Server.MaxHeaderValueCount` (default 500) | 1.27 |

### JSON

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| `omitempty` on a struct / `time.Time` / pointer | `omitzero` | 1.24 |
| `encoding/json` for a **new** format | `encoding/json/v2` | 1.27 |
| `json.Marshal` + `w.Write` | `json.MarshalWrite(w, v)` | 1.27 |
| `json.NewDecoder(r).Decode(&v)` | `json.UnmarshalRead(r, &v)` | 1.27 |
| `DisallowUnknownFields` on a Decoder | `json.RejectUnknownMembers(true)` option | 1.27 |
| Third-party fast JSON codecs | v2 (`Unmarshal` is much faster than v1) | 1.27 |

### Crypto

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| Hand-rolled token generator | `crypto/rand.Text()` | 1.24 |
| `golang.org/x/crypto/{sha3,hkdf,pbkdf2}` | `crypto/{sha3,hkdf,pbkdf2}` | 1.24 |
| `cipher.NewGCM` + manual nonce plumbing | `cipher.NewGCMWithRandomNonce` | 1.24 |
| `ecdsa.GenerateKey(curve, rand.Reader)` | `ecdsa.GenerateKey(curve, nil)` | 1.26 |
| `rsa.GenerateKey(rand.Reader, bits)` | `rsa.GenerateKey(nil, bits)` | 1.26 |
| `rsa.EncryptPKCS1v15` | `rsa.EncryptOAEP` | 1.26 |
| Rolling your own hybrid encryption | `crypto/hpke` (RFC 9180) | 1.26 |
| `tls.Config.Rand` | `cryptotest.SetGlobalRandom` | 1.27 |
| Classical-only signatures for long-lived data | `crypto/mldsa` (FIPS 204) | 1.27 |

### Filesystem and reflection

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| `filepath.Clean` + prefix checks | `os.OpenRoot(dir)` + `root.Open(name)` | 1.24 |
| Hand-written recursive copy | `os.CopyFS(dst, srcFS)` | 1.23 |
| `reflect.TypeOf(x)` with a static type | `reflect.TypeFor[T]()` | 1.22 |
| `for i := range t.NumField()` | `for f := range t.Fields()` | 1.26 |
| `v.Interface().(T)` | `reflect.TypeAssert[T](v)` | 1.25 |

### Logging

| Instead of (old) | Use (modern) | Since |
|---|---|---|
| `logrus` / `zap` in new code | `log/slog` | 1.21 |
| `slog.NewTextHandler(io.Discard, nil)` | `slog.DiscardHandler` | 1.24 |
| `slog.Group("k", anySlice...)` | `slog.GroupAttrs("k", attrs...)` | 1.25 |
| Custom tee handler | `slog.NewMultiHandler(h1, h2)` | 1.26 |

### Drop the dependency

| Third-party | Standard library | Since |
|---|---|---|
| `github.com/google/uuid`, `gofrs/uuid` | `uuid` | 1.27 |
| `golang.org/x/exp/{slices,maps}` | `slices`, `maps` | 1.21 / 1.23 |
| `golang.org/x/exp/constraints` | `cmp.Ordered` | 1.21 |
| `golang.org/x/exp/rand` | `math/rand/v2` | 1.22 |
| `gorilla/mux` for method + path routing | `net/http.ServeMux` | 1.22 |
| A `tools.go` file with blank imports | `go get -tool` + `go tool` | 1.24 |

---

## Go 1.27 syntax

Requires `go 1.27` in `go.mod`. Worked examples:
[Generics](references/MODERN-PATTERNS.md#generics).

- **Generic methods.** `func (l List[E]) Apply[F any](f func(E) F) List[F]`. Interface
  methods still cannot declare type parameters, and a generic method cannot implement one.
- **Promoted fields as literal keys.** `Record{ID: 7, Name: "x"}` instead of
  `Record{ID: 7, Meta: Meta{Name: "x"}}`. The embedded types traversed must not be pointers.
- **Function type inference everywhere.** `sortBy(cmp.Compare)` and
  `return cmp.Compare` infer their type arguments. Go 1.27.0 compiler bug: inference in a
  **composite-literal element** (`S{less: cmp.Compare}`) crashes with
  `internal compiler error: ... is not assignable`; write `cmp.Compare[int]` there.

---

## Examples

### math/rand/v2 (1.22+, generic method 1.27+)

```go
n := rand.IntN(100)                  // [0, 100)
d := rand.N(100 * time.Millisecond)  // generic: any integer-like type
j := r.N(time.Second)                // 1.27: same, as a method on *rand.Rand
```

Default source is ChaCha8 and auto-seeded. Never call `Seed`.

### UUIDs (1.27+)

```go
import "uuid"

id := uuid.New()   // v4, 122 random bits
key := uuid.NewV7() // timestamp-prefixed: sorts by creation time -- prefer for DB keys
u, err := uuid.Parse(s)
```

`UUID` is `[16]byte`: comparable, usable as a map key, and text-marshalable.

### JSON (1.24+ / 1.27+)

```go
type Event struct {
    Name  string    `json:"name"`
    Start time.Time `json:"start,omitzero"` // omitempty cannot omit a zero time.Time
    Count int       `json:"count,omitempty"`
}

// v2: stream, and reject junk instead of silently ignoring it.
err := json.UnmarshalRead(r, &e, json.RejectUnknownMembers(true))
err = json.MarshalWrite(w, e, jsontext.WithIndent("  "))
```

v2 defaults differ from v1 (nil slice -> `[]`, case-sensitive names, duplicate names and
invalid UTF-8 rejected). Do not switch an existing wire format without reading the
migration table in [MODERN-PATTERNS.md](references/MODERN-PATTERNS.md).

### Testing (1.24+ .. 1.27+)

```go
func BenchmarkProcess(b *testing.B) {
    data := expensiveSetup() // once, not b.N times
    for b.Loop() {           // no ResetTimer, no sink variable
        process(data)
    }
}

func TestTimeout(t *testing.T) {
    synctest.Test(t, func(t *testing.T) {
        srv := httptest.NewTestServer(t, handler) // in-memory net, auto-closed
        resp, err := srv.Client().Get("http://www.example.com/")
        // A time.Hour sleep in the handler resolves instantly.
        ...
    })
}
```

Inside a bubble: no `t.Run`, `t.Parallel` or `t.Deadline`; use `synctest.Sleep` over
`time.Sleep` so the system under test settles before you assert.

### Safe filesystem access (1.24+)

```go
root, err := os.OpenRoot("/var/data")
defer root.Close()

data, _ := root.ReadFile("config.json")
root.MkdirAll("a/b/c", 0o755)       // 1.25+
root.Rename("old", "new")           // 1.25+
_, err = root.Open("../outside.txt") // error: escapes the root
```

More snippets (iterators, routing, CSRF, crypto, logging):
[MODERN-PATTERNS.md](references/MODERN-PATTERNS.md).

---

## Toolchain

`go fix ./...` applies every modernizer below; `go fix -diff ./...` previews. Treat this
list as the checklist a reviewer will run:

`any` `atomictypes` `embedlit` `errorsastype` `forvar` `hostport` `inline` `mapsloop`
`minmax` `newexpr` `omitzero` `plusbuild` `rangeint` `reflecttypefor` `slicesbackward`
`slicescontains` `slicessort` `stditerators` `stringsbuilder` `stringscut`
`stringscutprefix` `stringsseq` `testingcontext` `unsafefuncs` `waitgroupgo`

(`waitgroup` was renamed `waitgroupgo` and `fmtappendf` was removed in 1.27.)

Also worth relying on (`//go:fix inline`, `go mod tidy` and tracing notes:
[MODERN-PATTERNS.md](references/MODERN-PATTERNS.md#modules-and-tooling)):

- `go test` runs the `stdversion` vet check by default (1.27): using an API newer than the
  `go` directive is now a test failure, not a runtime surprise.
- `go get -tool <pkg>` + `go tool <name>` replaces `tools.go`. (1.24)
- `go doc pkg@v1.2.3`, `go doc -ex pkg`, `go doc pkg.ExampleFoo` print versioned docs and
  example source. (1.27)

---

## Limitations

- Covers Go 1.22 -- 1.27 only; for a `go` line older than 1.22, use the idioms of that release.
- Modernizes API and language usage. It is not a style, naming or architecture guide.
- Automatic speedups are listed in [RELEASES.md](references/RELEASES.md). Go 1.27 `compress/flate`
  output bytes changed, so golden files for `gzip`, `zlib`, `zip` or `png` may need regenerating.

## Troubleshooting

| Error | Cause | Solution |
|---|---|---|
| `X requires go1.N or later (module is go1.M)` (`go vet`, stdversion) | API newer than the `go` line | Use the older form from the tables, or raise `go` deliberately |
| `internal compiler error: ... is not assignable` | Go 1.27.0 inference bug in a composite literal | Instantiate explicitly: `cmp.Compare[int]` |
| `go fix` rewrites unrelated files | Modernizers run on the whole module | Preview with `go fix -diff ./...`; commit the rewrite separately |
