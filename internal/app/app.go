// Package app implements the desktop window of elang-explorer and its headless
// text output. The window is drawn with mygo's native UI, so it opens without
// a webview and without a frontend build.
package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/alicesync/elang_explorer/internal/epl"
)

// App is the state of the browser window. Its view is a function of this
// state: MyGo calls view again whenever the window needs a frame.
type App struct {
	win *mygo.Window

	// doc is the parsed project, nil until one is chosen.
	doc     *epl.Document
	docPath string
	loading bool
	loadErr error

	// The left tree. root and nodes are rebuilt for every loaded document; open
	// keeps the expanded state by node key.
	root     *treeNode
	nodes    map[string]*treeNode
	open     map[string]bool
	selected string

	// The right panel's content is rendered lazily when the selection changes.
	detailKey  string
	detailBody string
	detailCode string

	// Embedded image resources are decoded once, on first preview, and kept
	// for later frames.
	bitmaps   map[int]*ui.Bitmap
	bitmapErr map[int]string

	// IDE-style code views: the whole project rendered as text code, and one
	// read-only syntax-highlighted editor per subprogram. States are cached so
	// scroll positions and selections survive frames.
	sourceText string
	codeStates map[string]*codeStateCache
	// codeSplit is the height of the detail pane above the code editor.
	codeSplit float32

	// loadSeq lets a slow parse be discarded when the user opens another file.
	loadSeq atomic.Uint64
}

func newApp() *App {
	return &App{
		nodes:      map[string]*treeNode{},
		open:       map[string]bool{},
		bitmaps:    map[int]*ui.Bitmap{},
		bitmapErr:  map[int]string{},
		codeStates: map[string]*codeStateCache{},
		codeSplit:  300,
	}
}

// Run opens the browser window. An empty path opens a file dialog once the
// window is ready; otherwise that file is loaded immediately.
func Run(path string) error {
	a := newApp()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "易语言项目浏览器",
			Width:     1200,
			Height:    780,
			MinWidth:  820,
			MinHeight: 520,
			Content:   ui.View(a.view),
		})
		if path != "" {
			go a.loadFile(path)
			return
		}
		go a.chooseFile()
	})
	return mygo.App.Run()
}

// view builds the whole window: toolbar, tree, detail panel and status bar.
func (a *App) view(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		a.toolbar(c)
		ui.Divider(c)
		switch {
		case a.loading:
			a.loadingView(c)
		case a.loadErr != nil:
			a.errorView(c)
		case a.doc == nil:
			a.welcomeView(c)
		default:
			a.mainView(c)
		}
		ui.Divider(c)
		a.statusBar(c)
	})
}

func (a *App) toolbar(c *ui.Context) {
	t := c.Theme()
	ui.Toolbar(c, func() {
		if ui.Button(c, "打开文件…").Clicked() {
			go a.chooseFile()
		}
		if a.doc != nil {
			if ui.Button(c, "重新加载").Clicked() {
				go a.loadFile(a.docPath)
			}
		}
		ui.Spacer(c)
		name := "未打开文件"
		if a.docPath != "" {
			name = a.docPath
		}
		ui.Text(c, name).FontSize(12).TextColor(t.TextMuted).SingleLine()
	}).Label("工具栏")
}

func (a *App) statusBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Padding(6, 16).Gap(12).Children(func() {
		ui.Text(c, "只读浏览：程序不会执行 .e 文件中的任何内容。").FontSize(11).TextColor(t.TextMuted)
		ui.Spacer(c)
		if a.doc != nil {
			ui.Textf(c, "%s · %d 个节点", formatFileSize(a.doc.FileSize), len(a.nodes)).FontSize(11).TextColor(t.TextMuted)
		}
	})
}

func (a *App) loadingView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(12).Children(func() {
		ui.Spinner(c)
		ui.Text(c, "正在解析项目文件…").FontSize(16).Bold()
		if a.docPath != "" {
			ui.Text(c, a.docPath).FontSize(12).TextColor(t.TextMuted).Selectable()
		}
	})
}

func (a *App) welcomeView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(14).Padding(32).Children(func() {
		ui.Text(c, "易语言项目浏览器").FontSize(28).Bold()
		ui.Text(c, "查看 .e 源码工程与 .ec 模块的结构：程序集、子程序、数据类型、常量资源、窗口与依赖模块。").
			FontSize(14).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(680)
		if ui.PrimaryButton(c, "打开 .e / .ec 文件…").Clicked() {
			go a.chooseFile()
		}
		ui.Text(c, "也可以直接运行：elang-explorer 文件.e").FontSize(12).TextColor(t.TextMuted)
	})
}

func (a *App) errorView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(12).Padding(40).Children(func() {
		ui.Text(c, "无法打开项目文件").FontSize(22).Bold().TextColor(t.Danger)
		if a.docPath != "" {
			ui.Text(c, a.docPath).FontSize(12).TextColor(t.TextMuted).Selectable()
		}
		ui.Text(c, a.loadErr.Error()).Selectable().MaxWidth(760)
		ui.Row(c).Gap(8).Children(func() {
			if ui.PrimaryButton(c, "重新选择文件…").Clicked() {
				go a.chooseFile()
			}
			if a.docPath != "" {
				if ui.Button(c, "重试").Clicked() {
					go a.loadFile(a.docPath)
				}
			}
		})
	})
}

func (a *App) mainView(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(400).FillHeight().Background(t.Surface).Children(func() {
			ui.Row(c).Padding(12, 14, 6, 14).Gap(8).Children(func() {
				ui.Text(c, "项目结构").Bold()
				ui.Spacer(c)
				ui.Textf(c, "%d 项", len(a.nodes)).FontSize(11).TextColor(t.TextMuted)
			})
			ui.Scroll(c.Key("tree-scroll")).Grow(1).Padding(2, 8, 12, 8).Children(func() {
				ui.Tree(c, func() {
					a.buildTreeNode(c, a.root)
				})
			})
		})
		ui.Divider(c)
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			a.detailView(c)
		})
	})
}

// buildTreeNode builds one item of the tree, saving its expanded state in
// a.open by key, as the gallery example does.
func (a *App) buildTreeNode(c *ui.Context, n *treeNode) {
	if n == nil {
		return
	}
	var open *bool
	var children func()
	if len(n.children) > 0 {
		value := a.open[n.key]
		open = &value
		defer func() { a.open[n.key] = value }()
		children = func() {
			for _, child := range n.children {
				a.buildTreeNode(c, child)
			}
		}
	}
	if ui.TreeItem(c, n.label, open, children).Selected(a.selected == n.key).Clicked() {
		a.selectNode(n.key)
	}
}

func (a *App) selectNode(key string) {
	if a.selected == key {
		return
	}
	a.selected = key
	// Invalidate the cached detail; it is re-rendered later in this frame,
	// because the detail panel is built after the tree.
	a.detailKey = ""
	a.detailBody = ""
	a.detailCode = ""
}

func (a *App) detailView(c *ui.Context) {
	t := c.Theme()
	n := a.nodes[a.selected]
	title := "详情"
	if n != nil {
		title = n.label
	}
	ui.Row(c).Padding(16, 18, 10, 18).Gap(10).Children(func() {
		ui.Text(c, title).FontSize(18).Bold().SingleLine()
		ui.Spacer(c)
		if n != nil && len(n.children) > 0 {
			ui.Textf(c, "%d 个子项", len(n.children)).FontSize(11).TextColor(t.TextMuted)
		}
		if n != nil && (n.isSource || n.code != nil) {
			ui.Text(c, "只读代码").FontSize(11).TextColor(t.TextMuted)
		}
	})
	ui.Divider(c)
	if n == nil {
		ui.Column(c).Fill().Center().Padding(32).Children(func() {
			ui.Text(c, "从左侧树中选择一个节点，即可查看它的详细信息。").TextColor(t.TextMuted)
		})
		return
	}

	// The whole project as IDE-style text code, in a syntax-highlighted,
	// read-only editor with line numbers.
	if n.isSource {
		a.sourcePane(c)
		return
	}

	// A subprogram with rendered code: declaration/detail text above, the
	// code in an editor below, resizable like the IDE's panes.
	code := a.detailCodeFor(n)
	if n.code != nil && code != "" {
		ui.SplitVertical(c, &a.codeSplit, func() {
			a.detailTextPane(c, n)
		}, func() {
			a.codePane(c, "code:"+a.selected, code, "易语言风格代码（只读）")
		}).Grow(1)
		return
	}

	ui.Scroll(c.Key("detail:"+a.selected)).Grow(1).Padding(16, 18).Children(func() {
		if body := a.detailBodyFor(n); body != "" {
			ui.Text(c, body).Selectable()
		}
		if n.image != nil {
			a.imagePreview(c, n.image)
		}
	})
}

// detailTextPane shows a node's detail text in its own scroll area.
func (a *App) detailTextPane(c *ui.Context, n *treeNode) {
	ui.Scroll(c.Key("detail:"+a.selected)).Grow(1).Padding(16, 18).Children(func() {
		if body := a.detailBodyFor(n); body != "" {
			ui.Text(c, body).Selectable()
		}
		if n.image != nil {
			a.imagePreview(c, n.image)
		}
	})
}

// sourcePane shows the whole project's IDE-style source text.
func (a *App) sourcePane(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		ui.Row(c).Padding(12, 18, 8, 18).Gap(10).Children(func() {
			ui.Text(c, "IDE 风格源码").Bold()
			ui.Textf(c, "%d 行 · %d 字符", strings.Count(a.sourceText, "\n")+1, len(a.sourceText)).
				FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Text(c, "与 IDE 文本代码类似，供阅读；支持选择/复制").FontSize(11).TextColor(t.TextMuted)
		})
		ui.Divider(c)
		editor.View(c, a.codeState("source", a.sourceText)).Grow(1).FillWidth()
	})
}

// codePane shows one subprogram's code in a read-only editor with line numbers
// and syntax highlighting.
func (a *App) codePane(c *ui.Context, key, code, label string) {
	t := c.Theme()
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		ui.Row(c).Padding(12, 18, 8, 18).Gap(10).Children(func() {
			ui.Text(c, label).Bold()
			ui.Textf(c, "%d 行 · %d 字符", strings.Count(code, "\n")+1, len(code)).
				FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.Text(c, "只读 · 可选择复制").FontSize(11).TextColor(t.TextMuted)
		})
		ui.Divider(c)
		editor.View(c, a.codeState(key, code)).Grow(1).FillWidth()
	})
}

// detailBodyFor renders (once per selection) the detail text of a node.
func (a *App) detailBodyFor(n *treeNode) string {
	if a.detailKey != a.selected {
		a.detailKey = a.selected
		a.detailBody = ""
		a.detailCode = ""
		if n.body != nil {
			a.detailBody = n.body()
		}
		if n.code != nil {
			a.detailCode = n.code()
		}
	}
	return a.detailBody
}

func (a *App) detailCodeFor(n *treeNode) string {
	if a.detailKey != a.selected {
		// detailBodyFor fills both; call it if the body was skipped.
		_ = a.detailBodyFor(n)
	}
	return a.detailCode
}

// imagePreview shows an embedded 图片 constant with ui.Image, decoding it once
// and keeping the bitmap for later frames.
func (a *App) imagePreview(c *ui.Context, constant *epl.Constant) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Divider(c)
		ui.Text(c, "图片预览").Bold()
		bitmap, errText := a.bitmapFor(constant)
		if bitmap == nil {
			ui.Text(c, "无法预览这张图片："+errText).TextColor(t.Danger)
			return
		}
		ui.Image(c, bitmap).FillWidth().Height(360).Fit(ui.Contain).Border(1, t.Border).Radius(8).
			Background(t.Background)
		w, h := ui.ImageSize(bitmap)
		ui.Textf(c, "解码尺寸：%d × %d 像素", int(w), int(h)).FontSize(12).TextColor(t.TextMuted)
	})
}

func (a *App) bitmapFor(constant *epl.Constant) (*ui.Bitmap, string) {
	if constant == nil {
		return nil, "没有图片数据"
	}
	if bitmap, ok := a.bitmaps[constant.Id]; ok {
		return bitmap, a.bitmapErr[constant.Id]
	}
	if errText, ok := a.bitmapErr[constant.Id]; ok {
		return nil, errText
	}
	data := constant.Bytes
	// Be tolerant of a parser that stores the payload under Value instead.
	if len(data) == 0 {
		if raw, ok := constant.Value.([]byte); ok {
			data = raw
		}
	}
	if len(data) == 0 {
		a.bitmapErr[constant.Id] = "图片数据为空"
		return nil, a.bitmapErr[constant.Id]
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		a.bitmapErr[constant.Id] = err.Error()
		return nil, a.bitmapErr[constant.Id]
	}
	a.bitmaps[constant.Id] = bitmap
	return bitmap, ""
}

// --- Loading -------------------------------------------------------------

// chooseFile asks the user for a project with the system's file dialog. It
// blocks, so it runs on a goroutine of its own.
func (a *App) chooseFile() {
	if a.win == nil {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  a.win,
		Title:   "打开易语言项目",
		Message: "选择 .e 源码工程或 .ec 模块文件",
		Filters: []mygo.FileFilter{{
			Name:       "易语言项目",
			Extensions: []string{"e", "ec"},
		}},
	})
	if err != nil {
		mygo.Dialog.Error("打开文件对话框失败", err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	a.loadFile(paths[0])
}

// loadFile parses path on the calling goroutine and then updates the window's
// state on the main thread.
func (a *App) loadFile(path string) {
	if path == "" || a.win == nil {
		return
	}
	seq := a.loadSeq.Add(1)
	a.win.Update(func() {
		a.loading = true
		a.loadErr = nil
		a.docPath = path
	})

	doc, err := parseProject(path)
	if err != nil {
		a.win.Update(func() {
			if a.loadSeq.Load() != seq {
				return
			}
			a.loading = false
			a.loadErr = err
		})
		go mygo.Dialog.Error("无法解析项目文件", err.Error())
		return
	}

	root, nodes := buildTree(doc)
	sourceText := doc.SourceText()
	a.win.Update(func() {
		if a.loadSeq.Load() != seq {
			// Another file was opened while this one parsed; drop the result.
			return
		}
		a.doc = doc
		a.docPath = path
		a.loading = false
		a.loadErr = nil
		a.root = root
		a.nodes = nodes
		a.open = defaultOpen()
		a.selected = "file"
		a.detailKey = ""
		a.detailBody = ""
		a.detailCode = ""
		a.bitmaps = make(map[int]*ui.Bitmap)
		a.bitmapErr = make(map[int]string)
		a.sourceText = sourceText
		a.codeStates = make(map[string]*codeStateCache)
		a.win.SetTitle("易语言项目浏览器 — " + filepath.Base(path))
	})
}

// parseProject turns a panic from the parser into an error, so that a damaged
// project can never take the window down.
func parseProject(path string) (doc *epl.Document, err error) {
	defer func() {
		if p := recover(); p != nil {
			doc = nil
			err = fmt.Errorf("解析时发生内部错误: %v", p)
		}
	}()
	return epl.ParseFile(path)
}
