package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"github.com/alicesync/elang_explorer/internal/epl"
)

// ScreenshotTarget is one documentation screenshot: a tree node selected with
// some branches expanded, rendered at a fixed size.
type ScreenshotTarget struct {
	// File is the output file name without the .png extension.
	File string
	// Title is a short description for the README table.
	Title string
	// Key is the tree node key to select.
	Key string
	// Open lists additional tree node keys to expand.
	Open []string
	// Dark renders the window in the dark appearance.
	Dark bool
}

// ScreenshotWidth and ScreenshotHeight are the size of the generated images in
// DIPs.
const (
	ScreenshotWidth  = 1200
	ScreenshotHeight = 780
)

// screenshotTargets is the scene list used by docs/screenshots. Every project
// yields the same scenes; the ids are resolved from the parsed document.
func screenshotTargets(doc *epl.Document) []ScreenshotTarget {
	targets := []ScreenshotTarget{
		{File: "01-overview", Title: "窗口总览：左侧目录树，右侧文件信息", Key: "file"},
		{File: "02-program-info", Title: "程序信息：程序名称/作者/备注/版本与系统信息", Key: "info.project"},
	}
	if doc.Code != nil {
		// Prefer the window program set (窗口程序集) if there is one.
		classID := 0
		for i := range doc.Code.Classes {
			if doc.Code.Classes[i].Form != 0 {
				classID = doc.Code.Classes[i].Id
				break
			}
		}
		if classID == 0 && len(doc.Code.Classes) > 0 {
			classID = doc.Code.Classes[0].Id
		}
		if classID != 0 {
			classKey := fmt.Sprintf("class.%d", classID)
			classOpen := []string{"classes", classKey, classKey + ".methods"}
			targets = append(targets, ScreenshotTarget{
				File: "03-classes", Title: "程序集与子程序树", Key: classKey, Open: classOpen,
			})
			// The first method of the window class that has rendered code.
			for i := range doc.Code.Methods {
				m := &doc.Code.Methods[i]
				if m.Class == classID && m.CodeText != "" {
					targets = append(targets, ScreenshotTarget{
						File:  "04-code-text",
						Title: "子程序详情与还原出的易语言风格代码（CodeText）",
						Key:   fmt.Sprintf("method.%d", m.Id),
						Open:  classOpen,
					})
					break
				}
			}
		}
	}
	if doc.Resource != nil {
		if len(doc.Resource.Forms) > 0 {
			form := doc.Resource.Forms[0]
			targets = append(targets, ScreenshotTarget{
				File:  "05-form",
				Title: "窗口与控件：名称、位置尺寸、可见状态与扩展数据",
				Key:   fmt.Sprintf("form.%d", form.Id),
				Open:  []string{"forms", fmt.Sprintf("form.%d", form.Id)},
			})
		}
		if len(doc.Resource.Constants) > 0 {
			targets = append(targets, ScreenshotTarget{
				File: "06-constants", Title: "程序常量：文本/数值/逻辑等资源", Key: "consts.text",
			})
		}
	}
	targets = append(targets,
		ScreenshotTarget{
			File: "08-ide-source", Title: "IDE 风格源码：整个工程展开为易语言文本代码",
			Key: "source",
		},
		ScreenshotTarget{
			File: "07-dark", Title: "深色外观", Key: "file", Dark: true,
		},
	)
	return targets
}

// Screenshot renders the browser window completely in memory, without a
// display or a GPU: mygo's ui.Tester draws the same view the desktop window
// draws. It is used to generate the documentation images.
func Screenshot(doc *epl.Document, selected string, openExtra []string, width, height int, dark bool) (*image.RGBA, error) {
	if doc == nil {
		return nil, fmt.Errorf("没有可渲染的项目")
	}
	if width <= 0 || height <= 0 {
		width, height = ScreenshotWidth, ScreenshotHeight
	}
	a := newApp()
	a.doc = doc
	a.docPath = doc.Path
	a.root, a.nodes = buildTree(doc)
	a.open = defaultOpen()
	a.sourceText = doc.SourceText()
	for _, key := range openExtra {
		a.open[key] = true
	}
	if selected == "" {
		selected = "file"
	}
	a.selected = selected
	a.detailKey = ""

	var tester *ui.Tester
	if dark {
		tester = ui.NewTesterWith(a.view, width, height, ui.TesterOptions{Dark: true})
	} else {
		tester = ui.NewTester(a.view, width, height)
	}
	tester.Frame()
	img := tester.Image()
	if img == nil {
		return nil, fmt.Errorf("ui.Tester 没有返回图像")
	}
	return img, nil
}

// WriteScreenshots renders the standard documentation scenes of one project
// into dir as PNG files and returns the written paths.
func WriteScreenshots(doc *epl.Document, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建截图目录失败: %w", err)
	}
	var written []string
	for _, target := range screenshotTargets(doc) {
		img, err := Screenshot(doc, target.Key, target.Open, ScreenshotWidth, ScreenshotHeight, target.Dark)
		if err != nil {
			return written, fmt.Errorf("渲染 %s 失败: %w", target.File, err)
		}
		path := filepath.Join(dir, target.File+".png")
		f, err := os.Create(path)
		if err != nil {
			return written, fmt.Errorf("创建 %s 失败: %w", path, err)
		}
		err = png.Encode(f, img)
		closeErr := f.Close()
		if err != nil {
			return written, fmt.Errorf("编码 %s 失败: %w", path, err)
		}
		if closeErr != nil {
			return written, fmt.Errorf("写入 %s 失败: %w", path, closeErr)
		}
		written = append(written, path)
	}
	return written, nil
}
