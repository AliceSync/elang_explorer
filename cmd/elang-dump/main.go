// Command elang-dump parses an 易语言 .e/.ec project and prints its structure as
// JSON on stdout. It is a headless development/verification tool; the desktop
// app in the module root provides the graphical browser.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/alicesync/elang_explorer/internal/epl"
)

func main() {
	args := os.Args[1:]
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "用法: elang-dump <file.e>")
		os.Exit(2)
	}
	doc, err := epl.ParseFile(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "解析失败:", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		fmt.Fprintln(os.Stderr, "输出失败:", err)
		os.Exit(1)
	}
}
