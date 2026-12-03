# ELang Explorer · 易语言 `.e` / `.ec` 工程浏览器

**简体中文** | [English](README.en.md)

[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-lightgrey)](#快速开始)
[![UI](https://img.shields.io/badge/UI-mygo%20native-6C47FF)](https://github.com/egoist/mygo)
[![Release](https://github.com/AliceSync/elang_explorer/actions/workflows/release.yml/badge.svg)](https://github.com/AliceSync/elang_explorer/releases)

用 [mygo](https://github.com/egoist/mygo)（纯 Go、无 cgo 的桌面应用框架）实现的易语言工程文件分析工具。读取易语言源码工程 `*.e` 与易模块 `*.ec`，解析出文件结构、程序信息、程序集/子程序、变量、数据类型、DLL 命令、常量资源、窗口与控件、模块依赖，并把子程序字节码还原成可读的易语言风格伪代码。

适合：接手/维护老易语言项目、做代码审查、分析来源不明的 `.e` 样本结构、研究易语言文件格式、给工具链做互操作。

> **安全边界**：本项目把 `.e` 当作**不可信二进制数据**解析，从不加载、编译或执行文件里的任何内容，也不依赖、不下载易语言的 exe/dll/fne/fnr/ec 等 Windows 组件。仓库里唯一的示例 [testdata/dns.e](testdata/dns.e) 是用户提供的纯数据样本（sha256 `aea47788…`），仅用于解析测试。

![窗口总览](docs/screenshots/01-overview.png)

## 功能

- **容器解析**：`CNWTEPRG` 魔数、100 字节段头、XOR 混淆段名、全部已知数据段与未知段容错。
- **程序信息**：程序名称、备注、作者、版本、版权、工程类型（源码/模块）、易语言版本、文本编码（GBK / Big5 / Shift-JIS）。
- **程序段**：程序集、子程序（公开/隐藏、返回值、参数、局部变量、静态变量）、全局变量、用户数据类型、DLL 命令、支持库引用、图标。
- **资源段**：窗口、控件树（位置尺寸、可见/禁用/锁定、父子关系、事件绑定、扩展数据）、菜单、常量（文本/数值/逻辑/日期）、图片/声音资源原始字节。
- **模块依赖**：引用的易模块（名称、路径、大小、修改时间、ID 范围）。
- **代码还原**：子程序 `ExpressionData` 字节码 → 语句/表达式树 → 易语言风格伪代码（如果/如果真/判断/循环/调用/运算符/常量/成员访问）。
- **IDE 风格源码**：把整个工程展开成易语言文本代码（`.版本` / `.程序集` / `.子程序` / `.参数` / `.局部变量` / `.数据类型` / `.DLL命令` / `.常量`），可直接复制。
- **只读代码编辑器**：mygo `ui/editor`，语法高亮（关键字/类型/字符串/常量/注释/数字）、行号、选择与复制；子程序详情为“声明信息 + 代码”上下分栏，可拖动分隔条。
- **可选信息**：初始模块段、编辑信息段、编辑器文件夹、辅助信息段、可丢失程序段、编译条件、外部文件记录。
- **两种形态**：mygo 原生 UI 桌面程序（左树右详情、图片预览、IDE 源码视图）；headless CLI（`--dump-json` / `--dump-text` / `--dump-source`），无显示器也能跑。

## 下载预编译版本

到 [Releases](https://github.com/AliceSync/elang_explorer/releases) 下载对应平台的压缩包（由 [release 工作流](.github/workflows/release.yml) 在打 tag 时构建）：

| 系统 | 架构 | 文件 |
|---|---|---|
| Linux | x86-64 / arm64 | `elang-explorer-<版本>-linux-{amd64,arm64}.tar.gz` |
| Windows | x86-64 / arm64 | `elang-explorer-<版本>-windows-{amd64,arm64}.zip` |
| macOS | Intel / Apple Silicon | `elang-explorer-<版本>-darwin-{amd64,arm64}.tar.gz` |

每个压缩包包含可执行文件、中英文 README、LICENSE 和格式文档；`SHA256SUMS` 可用于校验。

- Linux：GUI 需要系统安装 GTK 3 运行时（如 `libgtk-3-0`），headless 命令不需要；解压后 `chmod +x`。
- macOS：二进制未签名/未公证，首次运行可右键 →“打开”，或执行 `xattr -d com.apple.quarantine ./elang-explorer`。
- Windows：为方便 `--dump-*` 命令行，发布的是控制台子系统程序，双击时会同时出现控制台窗口。

如果只想自己构建，继续看下面的源码构建。

## 快速开始（源码构建）

要求 **Go 1.27+**。Linux 上运行桌面窗口另需 GTK 3 运行时（Debian/Ubuntu：`libgtk-3-0`）；headless 模式不需要。非 Linux 平台由 mygo 使用系统原生窗口，不需要额外依赖。

```bash
git clone https://github.com/AliceSync/elang_explorer.git
cd elang-explorer

# 构建
go build -o elang-explorer .

# 桌面窗口
./elang-explorer testdata/dns.e

# 无界面：完整结构导出为 JSON
./elang-explorer --dump-json testdata/dns.e > dns.json

# 无界面：人可读的树状摘要
./elang-explorer --dump-text testdata/dns.e

# 无界面：IDE 风格易语言源码文本
./elang-explorer --dump-source testdata/dns.e > dns.txt

# 不带参数启动会弹出系统文件选择框（.e / .ec）
./elang-explorer
```

发布新版本时推一个 tag 即可自动构建六个平台并创建 GitHub Release：

```bash
git tag -a v0.2.0 -m "v0.2.0"
git push origin v0.2.0
```

也可以手动运行：Actions → **Release** → Run workflow。`tag` 留空时只编译并把压缩包保留为 workflow artifacts（方便验证多平台编译）；填入 tag 时会在当前提交上自动创建该 tag（若尚不存在）并发布 Release。

开发/验证用的 headless 工具：

```bash
go run ./cmd/elang-dump testdata/dns.e > dns.json
python3 verify/reference.py testdata/dns.e   # 独立 Python 参考解析器
python3 verify/check.py                      # Go 输出 vs 参考数据，逐项比对
```

## 截图

| | |
|---|---|
| ![程序集](docs/screenshots/03-classes.png) | ![代码还原](docs/screenshots/04-code-text.png) |
| 程序集与子程序树 | 子程序详情 + 语法高亮的只读代码编辑器 |
| ![窗口控件](docs/screenshots/05-form.png) | ![常量](docs/screenshots/06-constants.png) |
| 窗口与控件 | 程序常量资源 |
| ![程序信息](docs/screenshots/02-program-info.png) | ![深色](docs/screenshots/07-dark.png) |
| 程序信息 | 深色外观 |
| ![IDE 源码](docs/screenshots/08-ide-source.png) | |
| IDE 风格源码：整个工程展开为易语言文本代码 | |

> 截图由 `go run ./cmd/elang-shot testdata/dns.e docs/screenshots` 生成：mygo 的 `ui.Tester` 在内存里逐帧绘制同一个窗口，无需显示器或 GPU。

## 从 `testdata/dns.e` 读出了什么

| 项目 | 结果 |
|---|---|
| 文件 | 935,489 字节，11 个段首尾相接、无 trailing |
| 易语言版本 / 编码 | 4.0 / GBK（简体中文） |
| 程序名称 / 作者 / 版权 | dns快速替换器 / 乐乐 / “随便写的 没版权” |
| 窗口 | 1 个：`_启动窗口`，10 个控件（含 209,513 字节的皮肤扩展数据） |
| 常量 | 184 个：97 文本 + 87 数值（无图片/声音） |
| 程序集 / 子程序 | 41 / 1779（7 个真实处理程序渲染出代码，1772 个模块接口空占位） |
| 全局变量 / 数据类型 / DLL 命令 | 6 / 20 / 559 |
| 支持库 | 3 个（krnln 5.3 / EX_UI 201408.30 / spec 3.1） |
| 依赖模块 | 1 个：精易模块 |

`__启动窗口_创建完毕` 的还原效果：

```e
特殊功能支持库::_Cmd4 (系统_取网络主DNS后缀 ())
状态.EX_UI界面库::_Type2_Member8 = “开始初始化...”
.如果真 (ping () == 0)
    状态.EX_UI界面库::_Type2_Member8 = “初始化完毕！” + 百度状态 + 状态114 + 谷歌状态 + 阿里状态
.如果真结束
```

> 占位名说明：支持库命令/常量的真实中文名保存在 Windows 的 `.fne/.fnr` 二进制里。本项目不加载这类组件，因此显示为稳定的 `_CmdN/_ConstN` 占位；ID、类型与引用关系是正确的。详见[已知限制](#已知限制)。

## 用 mygo 是怎么搭的

[mygo](https://github.com/egoist/mygo) 的定位正好匹配这个工具：**纯 Go、无 cgo、无 WebView/前端构建**，原生 UI 由框架自己绘制，单个几 MB 的二进制即可运行。窗口内容是应用状态的函数（即时模式 UI），输入用 `Clicked()/Selected()` 查询，非常适合“目录树 + 详情面板”这种检查器型工具。

![架构](docs/architecture.svg)

- **解析与界面完全解耦**：`internal/epl` + `internal/codedata` 是纯 Go、无 GUI 依赖、无网络、只读的解析库，可单独用于脚本、CI 或其它前端。
- **UI 只消费 `*epl.Document` 纯数据模型**：树在打开文件时构建一次；详情文本按选中项懒渲染并缓存，1779 个子程序的工程也不会每帧重算。
- **后台解析**：解析在 goroutine 中进行，用原子递增序号丢弃过期请求；主线程只负责渲染。
- **headless 优先**：`--dump-json/--dump-text` 在初始化 mygo 之前返回，服务器/CI 可直接使用；GUI 则由 `ui.NewTester` 在无显示器环境下逐帧渲染测试。
- **大资源安全**：图片资源用 `ui.DecodeBitmap` 解码预览（PNG/JPEG/GIF/BMP/WebP），解码失败只显示错误，不影响窗口。

| 用途 | 用到的 mygo API |
|---|---|
| 应用与窗口 | `mygo.App.WhenReady`、`mygo.NewWindow(mygo.WindowOptions{Content: ui.View(...)})` |
| 布局与控件 | `ui.Column/Row/Scroll/Tree/TreeItem/Button/Text/Spinner/Divider` |
| 主题 | `ui.Context.Theme()` 的 `Background/Surface/TextMuted/Danger` 等 |
| 文件选择 / 错误 | `mygo.Dialog.Open`、`mygo.Dialog.Error` |
| 图片预览 | `ui.DecodeBitmap` + `ui.Image` |
| 只读代码编辑器 | `ui/editor`：`NewBuffer` + `SetLanguage` + `editor.View`（自定义易语言语法高亮、行号） |
| 上下分栏 | `ui.SplitVertical`（拖动调整“声明/代码”面板） |
| 无头测试/截图 | `ui.NewTester(view, w, h).Frame()` / `.Image()` |

## `.e` 格式研究

`.e`/`.ec` 是“魔数 + 若干带校验和的数据段”的容器，段名用段 Key 做 XOR 混淆，内部字符串是 GBK 等编码，程序段与资源段各自有一套“按 ID 的块表”。完整逐字段笔记（段头布局、字符串/数组/块表原语、程序段、资源段、表达式字节码操作码）见 **[docs/FORMAT.md](docs/FORMAT.md)**。

研究只参考了开源公共领域的 [OpenEpl/EProjectFile](https://github.com/OpenEpl/EProjectFile)（C#，公共领域）与 [OpenEpl/TextECode](https://github.com/OpenEpl/TextECode)，再用 `testdata/dns.e` 逐字节验证。

## 验证

采用**双实现交叉比对**：

| 实现 | 说明 |
|---|---|
| Go 解析器 | `internal/epl` + `internal/codedata`，本仓库实现 |
| 独立 Python 参考实现 | [verify/reference.py](verify/reference.py)，仅依据 C# 参考实现从零编写，**不复用 Go 代码** |
| 对比脚本 | [verify/check.py](verify/check.py)：Go `--dump-json` vs Python 参考数据，逐项比较 |

对 dns.e 的结果：**68845 项全部 PASS**（段表、程序信息、窗口/控件、常量、程序集/子程序/变量/类型/DLL、依赖、可选段），Go 侧另有 9 个 `TestVerify*` 断言与 66 个截断前缀 + 结构性损坏 + 字节翻转的鲁棒性测试。

字节码渲染另有一轮独立审查：审查者用逐行移植 C# 的 Python oracle 对拍 1779 个子程序的方法体，节点清单与 7 个非空方法的渲染文本逐字符一致，并作为 golden 测试固化在 [internal/codedata/review_test.go](internal/codedata/review_test.go)。审查发现并修复了枚举字段顺序、数字格式、成员访问标志、日期亚秒 4 个缺陷。

复现：

```bash
source /etc/profile.d/go.sh   # 若 go 未在 PATH
go test ./...
python3 verify/reference.py testdata/dns.e
python3 verify/check.py
```

完整方法、结构摘要与限制见 **[docs/VERIFICATION.md](docs/VERIFICATION.md)**。

## 项目结构

```
.
├── main.go                    # mygo 应用入口 + 参数解析（GUI / dump-json / dump-text）
├── internal/
│   ├── epl/                   # 纯 Go 只读解析器（不依赖 GUI）
│   │   ├── sections.go        # 文件/段容器、段表扫描、段名解码
│   │   ├── reader.go          # 带边界检查的二进制读取原语
│   │   ├── model.go           # Document 及全部结构模型（可 JSON 序列化）
│   │   ├── document.go        # ParseFile/ParseBytes 调度与容错
│   │   ├── config.go          # 系统信息段、用户信息段
│   │   ├── code.go            # 程序段头/支持库/图标
│   │   ├── declarations.go    # 程序集/子程序/变量/数据类型/DLL
│   │   ├── resource.go        # 窗口/控件/菜单/常量/图片/声音
│   │   ├── deps.go / optional.go  # 易模块记录段、可选元数据段
│   │   ├── names.go           # ID→名称、数据类型名、库名回退
│   │   ├── codetext.go        # 子程序字节码 → 语句树 → 伪代码（集成点）
│   │   └── source.go          # IDE 风格全工程源码文本（--dump-source）
│   ├── codedata/              # 表达式/语句字节码解析器 + 渲染（独立子包）
│   └── app/                   # mygo 原生 UI 视图、树、详情、代码编辑器、截图生成
│       ├── language.go        # 易语言语法着色（编辑器 Tokenizer）
│       └── codeview.go        # 只读代码编辑器状态缓存
├── cmd/
│   ├── elang-dump/            # headless JSON 导出工具
│   └── elang-shot/            # 无显示器生成文档截图（ui.Tester）
├── testdata/dns.e             # 用户提供的参考工程（纯数据，不执行）
├── verify/                    # 独立 Python 参考实现 + 对比脚本
└── docs/
    ├── FORMAT.md              # .e 文件格式逆向分析笔记（逐字段）
    ├── VERIFICATION.md        # 交叉验证报告
    ├── architecture.svg       # 架构图
    └── screenshots/           # README 截图（ui.Tester 生成）
```

## 已知限制

- **加密工程不支持**：文件头为 `WTLE` 的密码保护工程会返回明确错误（未实现 RC4/EC 加密）；普通 `.e` / `.ec` 可读。
- **不加载支持库**：支持库命令/类型/常量的真实名称保存在 Windows 的 `.fne/.fnr` 二进制中，本项目不下载、不加载这类文件，名称显示为 `库名::_CmdN` / `_ConstN` 占位（不影响结构与 ID 解析）。
- **只读**：没有实现写回/回包；修改 `.e` 请使用易语言 IDE 或其他工具。
- **伪代码为结构级**：控制流、调用、变量、常量引用完整，但 IDE 风格源码采用 e2txt 式文本代码（ASCII 运算符/占位名），不是 IDE 的绘制样式；可能与 IDE 排版/语法糖有细节差异。
- **可选段只解析到结构**：编辑信息段2 的标签页内部布局、易包信息等只保留原始数据。
- 未测试易语言 5.x 之后新增的未知段；未知段保留原始字节并给出警告，不会导致整文件解析失败。

## 安全说明

- 解析器只读取字节，**从不执行、加载或编译 `.e` 内容**；没有 `exec`、没有网络请求、没有动态链接易语言组件。
- 仓库中不包含、不下载任何易语言 exe/dll/fne/fnr/ec 二进制；`testdata/dns.e` 是唯一示例，只用于解析测试。
- 解析对不可信输入做了边界检查、递归深度上限（2048）与 panic→error 兜底；截断/损坏文件不会导致进程崩溃。
- 如果你要分析来源不明的 `.e`，建议在隔离环境/虚拟机中进行，且不要打开易语言 IDE 加载它。

## 参与贡献

欢迎 Issue / PR。开发、测试与截图重新生成的命令见 [CONTRIBUTING.md](CONTRIBUTING.md)；安全问题请按 [SECURITY.md](SECURITY.md) 私下报告。

## 许可证与致谢

本项目以 [MIT License](LICENSE) 发布。

- 文件格式知识来自 [OpenEpl/EProjectFile](https://github.com/OpenEpl/EProjectFile)（QIQI.EProjectFile，**公共领域**）与 [OpenEpl/TextECode](https://github.com/OpenEpl/TextECode)；本项目是独立的 Go 只读实现。
- 桌面框架 [mygo](https://github.com/egoist/mygo)（MIT）。
- 中文字体渲染在测试/截图中使用系统字体（Noto Sans CJK）。

> 本项目仅用于格式研究、互操作性与自有项目维护。请勿用于侵犯他人版权或处理来源不明的可执行程序；`.e`/`.ec` 本身只作为数据读取。
