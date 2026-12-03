package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/alicesync/elang_explorer/internal/epl"
)

// loadReferenceProject parses the reference project used by the whole
// repository. The test slides over it when the file is not available, so that
// the app package can be tested on its own.
func loadReferenceProject(t *testing.T) *epl.Document {
	t.Helper()
	doc, err := epl.ParseFile("../../testdata/dns.e")
	if err != nil {
		t.Skipf("参考项目不可用: %v", err)
	}
	return doc
}

// newLoadedApp puts a parsed project into the same state loadFile produces, so
// that the view can be rendered without a window.
func newLoadedApp(t *testing.T, doc *epl.Document) *App {
	t.Helper()
	a := newApp()
	a.doc = doc
	a.docPath = doc.Path
	root, nodes := buildTree(doc)
	a.root = root
	a.nodes = nodes
	a.open = defaultOpen()
	a.selected = "file"
	a.sourceText = doc.SourceText()
	return a
}

// TestViewRendersProject renders the whole window headlessly with the
// reference project and selects one node of every kind, checking that no view
// panics and that the details reach the screen.
func TestViewRendersProject(t *testing.T) {
	doc := loadReferenceProject(t)
	a := newLoadedApp(t, doc)

	tt := ui.NewTester(a.view, 1200, 780)
	if !tt.HasText("文件信息") {
		t.Fatalf("树中没有“文件信息”，文本有：%v", tt.Texts())
	}
	if !tt.HasText("内容统计") {
		t.Fatalf("右侧没有文件详情")
	}

	// A representative node from every part of the tree. Method and class ids
	// come from the document itself so the test does not hard code them.
	var (
		sampleClass  *epl.ClassInfo
		sampleMethod *epl.MethodInfo
		sampleDLL    *epl.DllDeclare
		sampleForm   *epl.Form
		sampleConst  *epl.Constant
	)
	if doc.Code != nil {
		if len(doc.Code.Classes) > 0 {
			sampleClass = &doc.Code.Classes[0]
			if methods := doc.ClassMethods(sampleClass); len(methods) > 0 {
				sampleMethod = methods[0]
			}
		}
		if len(doc.Code.DllDeclares) > 0 {
			sampleDLL = &doc.Code.DllDeclares[0]
		}
	}
	if doc.Resource != nil {
		if len(doc.Resource.Forms) > 0 {
			sampleForm = &doc.Resource.Forms[0]
		}
		if len(doc.Resource.Constants) > 0 {
			sampleConst = &doc.Resource.Constants[0]
		}
	}

	keys := []string{
		"root", "file", "source", "info", "info.system", "info.project", "sections", "classes",
		"globals", "structs", "dlls", "consts", "forms", "deps", "libs", "consts.text",
		"consts.image", "consts.sound", "extra",
	}
	if sampleClass != nil {
		keys = append(keys,
			keyf("class.%d", sampleClass.Id),
			keyf("class.%d.methods", sampleClass.Id),
			keyf("class.%d.vars", sampleClass.Id),
		)
	}
	if sampleMethod != nil {
		keys = append(keys, keyf("method.%d", sampleMethod.Id))
	}
	if sampleDLL != nil {
		keys = append(keys, keyf("dll.%d", sampleDLL.Id))
	}
	if sampleForm != nil {
		keys = append(keys, keyf("form.%d", sampleForm.Id))
	}
	if sampleConst != nil {
		keys = append(keys, keyf("const.%d", sampleConst.Id))
	}

	rendered := 0
	for _, key := range keys {
		n := a.nodes[key]
		if n == nil {
			continue
		}
		a.selected = key
		a.detailKey = ""
		a.detailBody = ""
		a.detailCode = ""
		tt.Frame()
		rendered++
	}
	if rendered < len(keys)/2 {
		t.Fatalf("只渲染了 %d 个节点（期望至少 %d 个）", rendered, len(keys)/2)
	}

	// Selecting a subprogram must show its detail panel and, when the parser
	// rendered its code, the read-only code editor.
	if sampleMethod != nil {
		a.selected = keyf("method.%d", sampleMethod.Id)
		a.detailKey = ""
		tt.Frame()
		if !tt.HasText("【子程序】") {
			t.Fatalf("子程序详情没有渲染")
		}
	}
	if doc.Code != nil {
		var coded *epl.MethodInfo
		for i := range doc.Code.Methods {
			if doc.Code.Methods[i].CodeText != "" {
				coded = &doc.Code.Methods[i]
				break
			}
		}
		if coded == nil {
			t.Log("该项目没有已渲染代码文本的子程序，跳过 CodeText 显示检查")
		} else {
			a.selected = keyf("method.%d", coded.Id)
			a.detailKey = ""
			tt.Frame()
			if !tt.HasText("易语言风格代码（只读）") {
				t.Fatalf("子程序 %s 的代码编辑器没有显示", coded.Name)
			}
			if _, ok := a.codeStates["code:"+keyf("method.%d", coded.Id)]; !ok {
				t.Fatalf("子程序 %s 的代码编辑器状态没有缓存", coded.Name)
			}
		}
	}
}

// TestImageViewPreview checks that an embedded picture is decoded and drawn in
// the detail panel. dns.e contains no pictures, so this test builds a small
// synthetic constant.
func TestImageViewPreview(t *testing.T) {
	var encoded bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 60), G: uint8(y * 60), B: 200, A: 255})
		}
	}
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatalf("生成测试图片: %v", err)
	}
	data := encoded.Bytes()

	const imageID = 0x28000001
	doc := &epl.Document{
		Path:  "合成项目.e",
		Magic: epl.ProjectMagic,
		Resource: &epl.ResourceSection{
			Constants: []epl.Constant{{
				Id:    imageID,
				IdHex: "0x28000001",
				Name:  "测试图片",
				Kind:  epl.ConstantImage,
				Bytes: data,
				Size:  len(data),
			}},
		},
	}
	a := newLoadedApp(t, doc)
	imageKey := keyf("const.%d", imageID)
	if n := a.nodes[imageKey]; n == nil || n.image == nil {
		t.Fatalf("图片常量节点没有挂上预览数据")
	}
	a.selected = imageKey
	a.detailKey = ""
	tt := ui.NewTester(a.view, 1000, 720)
	tt.Frame()
	if !tt.HasText("图片预览") {
		t.Fatalf("详情里没有图片预览")
	}
	if !tt.HasText("解码尺寸") {
		t.Fatalf("图片没有解码成功；文本：%v", tt.Texts())
	}
}

// TestDumpTextHandlesMinimalDocument checks the headless text output does not
// depend on a complete project.
func TestDumpTextHandlesMinimalDocument(t *testing.T) {
	doc := &epl.Document{Path: "empty.e", Magic: epl.ProjectMagic}
	var out bytes.Buffer
	if err := DumpText(&out, doc); err != nil {
		t.Fatalf("DumpText: %v", err)
	}
	text := out.String()
	for _, want := range []string{"empty.e", "文件信息", "段表", "文件与程序信息"} {
		if !strings.Contains(text, want) {
			t.Errorf("DumpText 输出缺少 %q", want)
		}
	}
	// A nil document is a programmer error, not a crash.
	if err := DumpText(&out, nil); err == nil {
		t.Error("DumpText(nil) 应当返回错误")
	}
}

// keyf formats a tree node key, matching buildTree.
func keyf(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}

// TestScreenshotRendersProject checks that the documentation screenshot path
// works without a display and produces a full-size frame.
func TestScreenshotRendersProject(t *testing.T) {
	doc := loadReferenceProject(t)
	img, err := Screenshot(doc, "file", nil, 640, 420, false)
	if err != nil {
		t.Fatalf("Screenshot: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 640 || b.Dy() != 420 {
		t.Fatalf("截图像素尺寸 = %v, 期望 640x420", b)
	}
	// A rendered window must not be a single flat color.
	seen := map[uint32]struct{}{}
	for y := 0; y < img.Bounds().Dy(); y += 7 {
		for x := 0; x < img.Bounds().Dx(); x += 7 {
			r, g, b, _ := img.At(x, y).RGBA()
			seen[r<<16|g<<8|b] = struct{}{}
		}
	}
	if len(seen) < 16 {
		t.Fatalf("截图颜色种类只有 %d，疑似空白帧", len(seen))
	}
	if targets := screenshotTargets(doc); len(targets) < 6 {
		t.Fatalf("截图场景只有 %d 个", len(targets))
	}
	if _, err := Screenshot(nil, "file", nil, 100, 100, false); err == nil {
		t.Fatal("Screenshot(nil) 应当返回错误")
	}
}

// TestSourceViewRendersIDE checks the IDE-style project source view: it is
// generated, cached as a real code editor state, and contains declarations.
func TestSourceViewRendersIDE(t *testing.T) {
	doc := loadReferenceProject(t)
	a := newLoadedApp(t, doc)
	if a.sourceText == "" {
		t.Fatal("SourceText 为空")
	}
	for _, want := range []string{".版本 2", ".程序集 ", ".子程序 ", ".数据类型 ", ".DLL命令 ", ".常量 "} {
		if !strings.Contains(a.sourceText, want) {
			t.Errorf("IDE 源码缺少 %q", want)
		}
	}
	a.selected = "source"
	a.detailKey = ""
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	cache, ok := a.codeStates["source"]
	if !ok {
		t.Fatal("源码视图没有创建代码编辑器")
	}
	if got, want := strings.TrimRight(cache.state.Buffer.String(), "\n"), strings.TrimRight(a.sourceText, "\n"); got != want {
		t.Fatalf("编辑器缓冲区与源码不一致：len got=%d want=%d", len(got), len(want))
	}
	if !tt.HasText("IDE 风格源码") {
		t.Fatalf("源码视图标题没有显示；文本：%v", tt.Texts())
	}
}
