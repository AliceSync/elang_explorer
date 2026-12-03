# ELang Explorer · an 易语言 (EPL) `.e` / `.ec` project browser

[简体中文](README.md) | **English**

[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-lightgrey)](#quick-start)
[![UI](https://img.shields.io/badge/UI-mygo%20native-6C47FF)](https://github.com/egoist/mygo)
[![Release](https://github.com/AliceSync/elang_explorer/actions/workflows/release.yml/badge.svg)](https://github.com/AliceSync/elang_explorer/releases)

A desktop tool built with [mygo](https://github.com/egoist/mygo) — a pure-Go, cgo-free desktop framework — that parses **易语言 (Easy Programming Language, EPL)** project files: source projects (`*.e`) and modules (`*.ec`). It reads the file structure, program metadata, program sets and subprograms, variables, user-defined types, DLL declarations, constants and resources, windows and controls, and module dependencies. Method bodies (a bytecode blob) are decoded into a statement/expression tree and rendered as readable EPL-like pseudocode.

Use it to take over an old EPL codebase, review code, inspect the structure of an untrusted `.e` sample, study the file format, or build interoperable tooling.

> **Security boundary**: `.e` files are treated as **untrusted binary data**. Nothing inside them is loaded, compiled or executed, and no EPL Windows binaries (`exe`/`dll`/`fne`/`fnr`/`ec`) are downloaded or required. The only sample committed, [testdata/dns.e](testdata/dns.e), was provided by the user as pure data (sha256 `aea47788…`) and is only parsed.

![Overview](docs/screenshots/01-overview.png)

## Features

- **Container**: `CNWTEPRG` magic, 100-byte section headers, XOR-obfuscated section names, every known section, graceful handling of unknown ones.
- **Program metadata**: name, description, author, version, copyright, project kind (source/module), EPL version, text encoding (GBK / Big5 / Shift-JIS).
- **Code section**: program sets, subprograms (visibility, return type, parameters, local/static variables), global variables, user-defined structures, DLL declarations, support-library references, icon.
- **Resource section**: windows, control trees (geometry, visibility/disabled/locked flags, parent/children, event bindings, extension data), menus, constants (text/number/bool/date), raw image/sound resources.
- **Module dependencies**: referenced `.ec` modules with path, size, timestamp and defined id ranges.
- **Code rendering**: method-body bytecode → statement/expression tree → EPL-like pseudocode (`如果/如果真/判断/循环`, calls, operators, constants, member access).
- **IDE-style source**: the whole project rendered as EPL text code (`.版本` / `.程序集` / `.子程序` / `.参数` / `.局部变量` / `.数据类型` / `.DLL命令` / `.常量`), ready to copy.
- **Read-only code editor**: mygo `ui/editor` with syntax highlighting (keywords/types/strings/constants/comments/numbers), line numbers, selection and copy; a subprogram's detail is a resizable “declarations above, code below” split.
- **Optional sections**: initial module, editor info, editor folders, event indices, class publicity, losable section, conditional compilation, external file records.
- **Two modes**: mygo native-UI desktop window (tree + detail panel, image preview, IDE source view) and a headless CLI (`--dump-json` / `--dump-text` / `--dump-source`) that works without a display.

## Download prebuilt binaries

Grab the archive for your platform from [Releases](https://github.com/AliceSync/elang_explorer/releases); the [release workflow](.github/workflows/release.yml) builds them when a tag is pushed:

| Platform | Architectures | Asset |
|---|---|---|
| Linux | x86-64 / arm64 | `elang-explorer-<version>-linux-{amd64,arm64}.tar.gz` |
| Windows | x86-64 / arm64 | `elang-explorer-<version>-windows-{amd64,arm64}.zip` |
| macOS | Intel / Apple Silicon | `elang-explorer-<version>-darwin-{amd64,arm64}.tar.gz` |

Each archive contains the executable, both READMEs, LICENSE, the format notes, and `SHA256SUMS` is provided for verification.

- Linux: the GUI needs the GTK 3 runtime (e.g. `libgtk-3-0`); headless commands do not. `chmod +x` after extracting.
- macOS: the binary is unsigned and not notarized; use right-click → Open the first time, or `xattr -d com.apple.quarantine ./elang-explorer`.
- Windows: builds use the console subsystem so `--dump-*` works from a terminal; double-clicking also opens a console window.

To build from source instead, continue below.

## Quick start (from source)

Requires **Go 1.27+**. On Linux the desktop window additionally needs the GTK 3 runtime (`libgtk-3-0` on Debian/Ubuntu); headless mode does not. Other platforms use native system windows through mygo, with no extra dependencies.

```bash
git clone https://github.com/AliceSync/elang_explorer.git
cd elang-explorer

# Build
go build -o elang-explorer .

# Desktop window
./elang-explorer testdata/dns.e

# Headless: full structure as JSON
./elang-explorer --dump-json testdata/dns.e > dns.json

# Headless: readable outline
./elang-explorer --dump-text testdata/dns.e

# Headless: IDE-style EPL source text
./elang-explorer --dump-source testdata/dns.e > dns.txt

# With no argument the app opens a system file picker (.e / .ec)
./elang-explorer
```

Pushing a tag builds all six targets and creates a GitHub Release:

```bash
git tag -a v0.2.0 -m "v0.2.0"
git push origin v0.2.0
```

You can also run Actions → **Release** → Run workflow. With `tag` empty it only builds and keeps the archives as workflow artifacts (handy for checking every target); fill in a tag to publish a release, creating the tag at the built commit if it does not exist yet.

Developer/verification tools:

```bash
go run ./cmd/elang-dump testdata/dns.e > dns.json
python3 verify/reference.py testdata/dns.e   # independent Python reference parser
python3 verify/check.py                      # compare Go output against the reference
```

## Screenshots

| | |
|---|---|
| ![Program sets](docs/screenshots/03-classes.png) | ![Code](docs/screenshots/04-code-text.png) |
| Program sets and subprograms | Subprogram details and the syntax-highlighted read-only code editor |
| ![Form](docs/screenshots/05-form.png) | ![Constants](docs/screenshots/06-constants.png) |
| Window and controls | Program constants |
| ![Program info](docs/screenshots/02-program-info.png) | ![Dark](docs/screenshots/07-dark.png) |
| Program information | Dark appearance |
| ![IDE source](docs/screenshots/08-ide-source.png) | |
| IDE-style source: the whole project as EPL text code | |

> Screenshots are produced by `go run ./cmd/elang-shot testdata/dns.e docs/screenshots`: mygo's `ui.Tester` draws the very same window in memory, with no display or GPU.

## What it reads from `testdata/dns.e`

| Item | Value |
|---|---|
| File | 935,489 bytes, 11 contiguous sections, no trailing bytes |
| EPL version / encoding | 4.0 / GBK (Simplified Chinese) |
| Program name / author / copyright | dns快速替换器 / 乐乐 / “随便写的 没版权” |
| Windows | 1: `_启动窗口`, 10 controls (including 209,513 bytes of skin extension data) |
| Constants | 184: 97 text + 87 numeric (no image/sound) |
| Program sets / subprograms | 41 / 1779 (7 real handlers render code; 1772 module-interface placeholders) |
| Globals / structs / DLL declarations | 6 / 20 / 559 |
| Support libraries | 3 (krnln 5.3 / EX_UI 201408.30 / spec 3.1) |
| Module dependencies | 1: 精易模块 |

Rendered `__启动窗口_创建完毕`:

```e
特殊功能支持库::_Cmd4 (系统_取网络主DNS后缀 ())
状态.EX_UI界面库::_Type2_Member8 = “开始初始化...”
.如果真 (ping () == 0)
    状态.EX_UI界面库::_Type2_Member8 = “初始化完毕！” + 百度状态 + 状态114 + 谷歌状态 + 阿里状态
.如果真结束
```

> About the placeholder names: real command/constant names live in Windows `.fne/.fnr` support-library binaries. This project deliberately does not load or ship them, so names appear as stable `_CmdN/_ConstN` placeholders; ids, types and references are correct. See [Known limitations](#known-limitations).

## How mygo is used

[mygo](https://github.com/egoist/mygo) fits this kind of tool: **pure Go, no cgo, no WebView and no frontend build**; it draws native UI itself and ships as one small binary. Views are functions of the app state (immediate-mode UI) and input is queried with `Clicked()/Selected()` — ideal for a tree + inspector layout.

![Architecture](docs/architecture.svg)

- **Parsing and UI are fully decoupled**: `internal/epl` + `internal/codedata` are pure Go, GUI-free, network-free, read-only libraries usable from scripts, CI or other UIs.
- **The UI only consumes a plain `*epl.Document`**: the tree is built once per file; the detail text is rendered lazily and cached, so a project with 1779 subprograms never re-renders everything per frame.
- **Background parsing**: parsing runs in a goroutine; an atomic sequence number discards stale requests. The main thread only renders.
- **Headless first**: `--dump-json/--dump-text` return before mygo is initialized, so servers and CI can use them; the GUI itself is tested frame by frame with `ui.NewTester` without a display.
- **Large resources are safe**: image resources are previewed with `ui.DecodeBitmap` (PNG/JPEG/GIF/BMP/WebP); a decode failure only shows an error.

| Purpose | mygo API |
|---|---|
| App / window | `mygo.App.WhenReady`, `mygo.NewWindow(mygo.WindowOptions{Content: ui.View(...)})` |
| Layout / widgets | `ui.Column/Row/Scroll/Tree/TreeItem/Button/Text/Spinner/Divider` |
| Theme | `ui.Context.Theme()` (`Background/Surface/TextMuted/Danger`, ...) |
| File picker / errors | `mygo.Dialog.Open`, `mygo.Dialog.Error` |
| Image preview | `ui.DecodeBitmap` + `ui.Image` |
| Read-only code editor | `ui/editor`: `NewBuffer` + `SetLanguage` + `editor.View` (EPL tokenizer, line numbers) |
| Split panes | `ui.SplitVertical` (draggable declarations/code divider) |
| Headless test/screenshot | `ui.NewTester(view, w, h).Frame()` / `.Image()` |

## The `.e` format

An `.e`/`.ec` file is a container: a magic string followed by checksummed sections, with section names XOR-obfuscated by the section key, strings in GBK (or Big5/Shift-JIS) and “block tables” keyed by object ids in the code and resource sections. The full field-by-field write-up (section header layout, string/array/block primitives, code section, resource section, bytecode opcodes) is in **[docs/FORMAT.md](docs/FORMAT.md)** (Chinese, with tables).

The format work only consulted the public-domain [OpenEpl/EProjectFile](https://github.com/OpenEpl/EProjectFile) (C#) and [OpenEpl/TextECode](https://github.com/OpenEpl/TextECode), and was verified byte by byte against `testdata/dns.e`.

## Verification

A **dual-implementation cross-check**:

| Implementation | Purpose |
|---|---|
| Go parser | `internal/epl` + `internal/codedata`, this repository |
| Independent Python reference | [verify/reference.py](verify/reference.py), written from scratch against the C# reference, **not reusing Go code** |
| Comparison script | [verify/check.py](verify/check.py): Go `--dump-json` vs the Python reference, item by item |

Result for dns.e: **all 68845 comparisons PASS** (sections, program info, windows/controls, constants, classes/subprograms/variables/structs/DLL declarations, dependencies, optional sections), plus 9 `TestVerify*` assertions and robustness tests over 66 truncated prefixes, structural corruptions and byte flips.

Bytecode rendering got a second independent review: a reviewer's Python oracle, a line-by-line port of the C# implementation, cross-checked all 1779 method bodies; the AST node counts and the rendered text of the 7 non-empty methods matched character by character, and are pinned as golden tests in [internal/codedata/review_test.go](internal/codedata/review_test.go). The review found and fixed 4 real defects (enum field order, number formatting, member-access flag, date sub-second handling).

Reproduce:

```bash
go test ./...
python3 verify/reference.py testdata/dns.e
python3 verify/check.py
```

Methods, structure summary and limitations are in **[docs/VERIFICATION.md](docs/VERIFICATION.md)** (Chinese).

## Project layout

```
.
├── main.go                    # mygo app entry + CLI (GUI / dump-json / dump-text)
├── internal/
│   ├── epl/                   # pure-Go read-only parser (GUI-free)
│   ├── codedata/              # method-body bytecode → AST → pseudocode renderer
│   └── app/                   # mygo native UI views, tree, details, screenshot generator
├── cmd/
│   ├── elang-dump/            # headless JSON dump
│   └── elang-shot/            # headless documentation screenshots (ui.Tester)
├── testdata/dns.e             # reference project supplied by the user (data only, never executed)
├── verify/                    # independent Python reference + comparison scripts
└── docs/
    ├── FORMAT.md              # field-by-field format notes
    ├── VERIFICATION.md        # cross-verification report
    ├── architecture.svg
    └── screenshots/           # README images generated by ui.Tester
```

## Known limitations

- **Encrypted projects are not supported**: files starting with a `WTLE` magic (password-protected `.e`, encrypted `.ec`) return a clear error. Plain `.e` / `.ec` work.
- **Support libraries are not loaded**: real command/type/constant names live in Windows `.fne/.fnr` binaries; this project neither downloads nor loads them, so names appear as `_CmdN` / `_ConstN` placeholders (ids and references are still correct).
- **Read-only**: no writer/repacker. Use the EPL IDE or other tools to modify projects.
- **Structural pseudocode**: control flow, calls, variables and constant references are complete, but the IDE-style source is e2txt-like text code (ASCII operators, placeholder names), not the IDE's own drawing; formatting/desugaring may differ slightly.
- **Optional sections are decoded to structure only**: inner tab layouts of editor-info, EPackage info, etc. are kept as raw data.
- Unknown sections introduced after EPL 5.x are kept raw with a warning; they never abort the whole parse.

## Security

- The parser only reads bytes: it **never executes, loads or compiles `.e` content**, makes no network requests, and links no EPL components.
- No EPL Windows binaries are shipped or downloaded. `testdata/dns.e` is the only sample and is parsed as data.
- Untrusted input is handled with bounds checks, a recursion-depth limit (2048) and panic-to-error recovery; truncated or corrupted files cannot crash the process.
- If you inspect an untrusted `.e`, prefer an isolated VM, and do not open it with the EPL IDE.

## Contributing

Issues and PRs are welcome. Build/test/screenshot commands are in [CONTRIBUTING.md](CONTRIBUTING.md); please report security issues privately as described in [SECURITY.md](SECURITY.md).

## License & credits

Released under the [MIT License](LICENSE).

- Format knowledge from [OpenEpl/EProjectFile](https://github.com/OpenEpl/EProjectFile) (QIQI.EProjectFile, **public domain**) and [OpenEpl/TextECode](https://github.com/OpenEpl/TextECode). This project is an independent Go, read-only implementation.
- Desktop framework: [mygo](https://github.com/egoist/mygo) (MIT).
- Chinese text in tests/screenshots renders with system fonts (Noto Sans CJK).

> For format research, interoperability and maintaining your own projects only. Do not use it to infringe copyright or to handle untrusted executables; `.e`/`.ec` files are read as data only.
