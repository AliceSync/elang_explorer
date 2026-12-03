// Command elang-shot renders the documentation screenshots of an 易语言
// project without a display: it draws the same window the desktop app draws,
// through mygo's headless ui.Tester, and writes PNG files.
//
// Usage:
//
//	go run ./cmd/elang-shot testdata/dns.e docs/screenshots
package main

import (
	"fmt"
	"os"

	"github.com/alicesync/elang_explorer/internal/app"
	"github.com/alicesync/elang_explorer/internal/epl"
)

func main() {
	args := os.Args[1:]
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "用法: elang-shot <文件.e> <输出目录>")
		os.Exit(2)
	}
	doc, err := epl.ParseFile(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "解析失败:", err)
		os.Exit(1)
	}
	paths, err := app.WriteScreenshots(doc, args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "生成截图失败:", err)
		os.Exit(1)
	}
	for _, path := range paths {
		fmt.Println(path)
	}
}
