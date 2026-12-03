# Contributing

Thanks for taking a look at ELang Explorer! This is a small Go project; the notes below keep
changes consistent.

## Requirements

- Go 1.27+ (`source /etc/profile.d/go.sh` if `go` is not on your `PATH` in this environment)
- Python 3.10+ for the independent reference parser in `verify/`
- On Linux, GTK 3 runtime for actually running the desktop window; building and headless
  modes need nothing extra.

## Build and test

```bash
go build -o elang-explorer .
go vet ./...
go test ./...
```

The parser has no GUI dependency, so most work can be tested headlessly:

```bash
go run ./cmd/elang-dump testdata/dns.e > /tmp/dns.json
go run ./cmd/elang-shot testdata/dns.e docs/screenshots   # regenerate README images
python3 verify/reference.py testdata/dns.e
python3 verify/check.py
```

## Where things live

| Path | Contents |
|---|---|
| `internal/epl` | container/section parsing, declarations, resources, names, dump helpers |
| `internal/codedata` | method-body bytecode parser and renderer (independent package) |
| `internal/app` | mygo native UI: state, tree, detail rendering, screenshot generation |
| `cmd/` | headless developer tools |
| `verify/` | independent Python reference implementation and comparison script |
| `docs/` | format notes, verification report, architecture diagram, screenshots |

## Guidelines

- Keep `internal/epl` and `internal/codedata` **read-only and GUI-free**. No network, no
  `os/exec`, no writing to input files.
- Any parser change must keep `go test ./...` green and be checked against
  `python3 verify/check.py` (the independent Python implementation).
- When you change a user-visible view, regenerate the screenshots with `cmd/elang-shot` so the
  README stays current.
- `gofmt` your code; keep comments in English in Go sources, README in Chinese + English.
- Never commit 易语言 binaries (`exe`/`dll`/`fne`/`fnr`/`ec`) or untrusted `.e` files. The only
  allowed sample is `testdata/dns.e`, and it is treated as data.

## Releases

Pushing a tag builds the release:

```bash
git tag -a v0.2.0 -m "v0.2.0"
git push origin v0.2.0
```

`.github/workflows/release.yml` then:

1. cross-compiles `elang-explorer` for linux/windows/darwin on amd64/arm64 with
   `CGO_ENABLED=0` (mygo is pure Go, so any runner builds every target);
2. packages each target with the READMEs, LICENSE and `docs/FORMAT.md`
   (`.tar.gz` on Linux/macOS, `.zip` on Windows), writes `SHA256SUMS`;
3. publishes a GitHub Release for the tag with generated notes.

The workflow can also be dispatched manually (Actions → Release → Run workflow):

- with `tag` empty it builds the six archives and keeps them as workflow
  artifacts (no release), which is the quickest way to check every target;
- with a `tag` it also publishes that GitHub Release, creating the tag at the
  built commit when it does not exist yet. Targets are the matrix in `release.yml`; delete or add
entries there to change them. Builds are unsigned; macOS users may need to allow
the binary in System Settings or clear the quarantine flag.

## Commit / PR

Small, focused commits with a clear message. In a PR, describe the format change or feature,
the commands you ran, and any known limitation. Security issues: see `SECURITY.md` instead of
a public PR.
