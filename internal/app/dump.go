package app

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/alicesync/elang_explorer/internal/epl"
)

// DumpText writes a human readable outline of a parsed project to w. It is the
// headless counterpart of the window's tree: every category and item of the
// tree, followed by the file, system and project information and the section
// table. Nothing is executed; the output only describes parsed data.
func DumpText(w io.Writer, doc *epl.Document) error {
	if doc == nil {
		return fmt.Errorf("没有可输出的项目")
	}
	bw := bufio.NewWriter(w)

	root, _ := buildTree(doc)
	fmt.Fprintf(bw, "易语言项目结构: %s\n", doc.Path)
	fmt.Fprintln(bw, strings.Repeat("=", 72))
	writeTreeOutline(bw, root, 0)

	fmt.Fprintln(bw)
	fmt.Fprintln(bw, strings.Repeat("=", 72))
	fmt.Fprintln(bw, "文件与程序信息")
	fmt.Fprintln(bw, strings.Repeat("-", 72))
	fmt.Fprintln(bw, fileInfoText(doc))
	fmt.Fprintln(bw)
	fmt.Fprintln(bw, systemInfoText(doc.SystemInfo))
	fmt.Fprintln(bw)
	fmt.Fprintln(bw, projectInfoText(doc.ProjectConfig))
	fmt.Fprintln(bw)
	fmt.Fprintln(bw, sectionsOverviewText(doc))

	if len(doc.Warnings) > 0 {
		fmt.Fprintln(bw)
		fmt.Fprintln(bw, warningsText(doc))
	}
	return bw.Flush()
}

// writeTreeOutline prints the tree as indented labels, with the category
// counts that the labels already carry.
func writeTreeOutline(w *bufio.Writer, n *treeNode, depth int) {
	if n == nil {
		return
	}
	// The root is the file name; the first level of children is the top of
	// the outline.
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(w, "%s%s\n", indent, n.label)
	for _, child := range n.children {
		writeTreeOutline(w, child, depth+1)
	}
}
