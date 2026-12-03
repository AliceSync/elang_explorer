// Command elang-explorer browses the structure of 易语言 (Easy Programming
// Language) project files.
//
// It opens a native desktop window that shows a project as a tree on the left
// and the details of the chosen item on the right, with read-only,
// syntax-highlighted code views. The same parser can be used without a
// display, for scripts and tests:
//
//	elang-explorer 文件.e                 # 图形界面
//	elang-explorer --dump-json 文件.e     # 只解析，输出 JSON
//	elang-explorer --dump-text 文件.e     # 只解析，输出可读文本结构
//	elang-explorer --dump-source 文件.e   # 输出 IDE 风格源码（易语言文本代码）
//
// Parsing is strictly read-only: no byte of a project file is ever executed.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/alicesync/elang_explorer/internal/app"
	"github.com/alicesync/elang_explorer/internal/epl"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	var (
		dumpJSON   = flag.Bool("dump-json", false, "解析文件并以 JSON 输出，不启动图形界面")
		dumpText   = flag.Bool("dump-text", false, "解析文件并以可读文本输出，不启动图形界面")
		dumpSource = flag.Bool("dump-source", false, "输出 IDE 风格的易语言源码文本，不启动图形界面")
		showVer    = flag.Bool("version", false, "输出版本号并退出")
	)
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "用法:")
		fmt.Fprintln(out, "  elang-explorer [文件.e]                打开图形界面浏览结构")
		fmt.Fprintln(out, "  elang-explorer --dump-json 文件.e      解析并输出 JSON（headless）")
		fmt.Fprintln(out, "  elang-explorer --dump-text 文件.e      解析并输出可读文本结构（headless）")
		fmt.Fprintln(out, "  elang-explorer --dump-source 文件.e    解析并输出 IDE 风格源码（headless）")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "不指定文件时，程序会打开文件选择对话框。")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "选项:")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVer {
		fmt.Printf("elang-explorer %s\n", version)
		return
	}

	modes := 0
	for _, on := range []bool{*dumpJSON, *dumpText, *dumpSource} {
		if on {
			modes++
		}
	}
	if modes > 1 {
		fmt.Fprintln(os.Stderr, "elang-explorer: --dump-json、--dump-text、--dump-source 只能选一个")
		os.Exit(2)
	}

	// Headless modes: parse and print, without touching the GUI or the
	// windowing system at all.
	if modes == 1 {
		args := flag.Args()
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "elang-explorer: 需要且只能指定一个 .e/.ec 文件")
			flag.Usage()
			os.Exit(2)
		}
		if err := dump(args[0], *dumpJSON, *dumpText); err != nil {
			fmt.Fprintf(os.Stderr, "elang-explorer: %v\n", err)
			os.Exit(1)
		}
		return
	}

	args := flag.Args()
	if len(args) > 1 {
		fmt.Fprintln(os.Stderr, "elang-explorer: 一次只能打开一个文件")
		flag.Usage()
		os.Exit(2)
	}
	path := ""
	if len(args) == 1 {
		path = args[0]
	}
	if err := app.Run(path); err != nil {
		fmt.Fprintf(os.Stderr, "elang-explorer: %v\n", err)
		os.Exit(1)
	}
}

// dump parses path and writes it to standard output as JSON, as a readable
// outline, or as IDE-style source text.
func dump(path string, asJSON, asText bool) error {
	doc, err := epl.ParseFile(path)
	if err != nil {
		return err
	}
	switch {
	case asJSON:
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		// Keep Chinese readable instead of \uXXXX escapes.
		enc.SetEscapeHTML(false)
		if err := enc.Encode(doc); err != nil {
			return fmt.Errorf("输出 JSON 失败: %w", err)
		}
		return nil
	case asText:
		return app.DumpText(os.Stdout, doc)
	default:
		if _, err := io.WriteString(os.Stdout, doc.SourceText()); err != nil {
			return fmt.Errorf("输出源码失败: %w", err)
		}
		return nil
	}
}
