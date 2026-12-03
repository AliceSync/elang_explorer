package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/alicesync/elang_explorer/internal/epl"
)

// treeNode is one item of the left-hand tree. The body function renders the
// right-hand detail when the node is selected, and is called lazily so that a
// project with thousands of subprograms does not render every detail up front.
type treeNode struct {
	key      string
	label    string
	children []*treeNode

	// body renders the detail text. Category nodes have one too, summarizing
	// what they hold.
	body func() string
	// code returns a subprogram's CodeText, shown under the detail.
	code func() string
	// image points at the 图片 constant to preview, if this node is one.
	image *epl.Constant
	// isSource marks the node showing the whole project as IDE-style source.
	isSource bool
}

// buildTree converts a parsed document into the tree the window shows. The
// returned index maps node keys to nodes for selection lookups.
func buildTree(doc *epl.Document) (*treeNode, map[string]*treeNode) {
	root := &treeNode{
		key:   "root",
		label: displayFileName(doc),
		body:  func() string { return fileInfoText(doc) },
	}
	add := func(n *treeNode) { root.children = append(root.children, n) }

	add(&treeNode{
		key:   "file",
		label: "文件信息",
		body:  func() string { return fileInfoText(doc) },
	})
	add(&treeNode{
		key:      "source",
		label:    "IDE 风格源码",
		isSource: true,
	})

	// --- 程序信息 -------------------------------------------------------
	info := &treeNode{
		key:   "info",
		label: "程序信息",
		body:  func() string { return projectInfoSummaryText(doc) },
	}
	if si := doc.SystemInfo; si != nil {
		info.children = append(info.children, &treeNode{
			key:   "info.system",
			label: "系统信息",
			body:  func() string { return systemInfoText(si) },
		})
	}
	if pc := doc.ProjectConfig; pc != nil {
		info.children = append(info.children, &treeNode{
			key:   "info.project",
			label: "用户信息",
			body:  func() string { return projectInfoText(pc) },
		})
	}
	add(info)

	// --- 段表 -----------------------------------------------------------
	sections := &treeNode{
		key:   "sections",
		label: fmt.Sprintf("段表 (%d)", len(doc.Sections)),
		body:  func() string { return sectionsOverviewText(doc) },
	}
	for i := range doc.Sections {
		sec := doc.Sections[i]
		sections.children = append(sections.children, &treeNode{
			key:   fmt.Sprintf("section.%d", i),
			label: fmt.Sprintf("%s  [%s]", sectionDisplayName(sec), sec.KeyHex),
			body:  func() string { return sectionText(sec) },
		})
	}
	add(sections)

	// --- 程序集 / 子程序 -------------------------------------------------
	if code := doc.Code; code != nil {
		classes := &treeNode{
			key:   "classes",
			label: fmt.Sprintf("程序集 (%d)", len(code.Classes)),
			body:  func() string { return classesOverviewText(doc) },
		}
		for i := range code.Classes {
			class := &code.Classes[i]
			children := make([]*treeNode, 0, 2)
			if methods := doc.ClassMethods(class); len(methods) > 0 {
				group := &treeNode{
					key:   fmt.Sprintf("class.%d.methods", class.Id),
					label: fmt.Sprintf("子程序 (%d)", len(methods)),
					body:  func() string { return methodsOverviewText("子程序", methods) },
				}
				for _, method := range methods {
					if method == nil {
						continue
					}
					m := method
					group.children = append(group.children, &treeNode{
						key:   fmt.Sprintf("method.%d", m.Id),
						label: methodLabel(doc, m),
						body:  func() string { return methodText(doc, m) },
						code:  func() string { return m.CodeText },
					})
				}
				children = append(children, group)
			}
			if len(class.Variables) > 0 {
				group := &treeNode{
					key:   fmt.Sprintf("class.%d.vars", class.Id),
					label: fmt.Sprintf("程序集变量 (%d)", len(class.Variables)),
					body:  func() string { return variableGroupText(doc, "程序集变量", class.Variables) },
				}
				for j := range class.Variables {
					v := class.Variables[j]
					group.children = append(group.children, &treeNode{
						key:   fmt.Sprintf("class.%d.var.%d", class.Id, v.Id),
						label: variableLabel(doc, v),
						body:  func() string { return variableText(doc, v) },
					})
				}
				children = append(children, group)
			}
			classes.children = append(classes.children, &treeNode{
				key:      fmt.Sprintf("class.%d", class.Id),
				label:    classLabel(doc, class),
				children: children,
				body:     func() string { return classText(doc, class) },
			})
		}
		add(classes)

		// Methods that belong to no 程序集 are shown as their own group so
		// that no subprogram is lost.
		var free []*epl.MethodInfo
		for i := range code.Methods {
			if code.Methods[i].Class == 0 {
				free = append(free, &code.Methods[i])
			}
		}
		if len(free) > 0 {
			group := &treeNode{
				key:   "methods",
				label: fmt.Sprintf("独立子程序 (%d)", len(free)),
				body:  func() string { return methodsOverviewText("独立子程序", free) },
			}
			for _, method := range free {
				m := method
				group.children = append(group.children, &treeNode{
					key:   fmt.Sprintf("method.%d", m.Id),
					label: methodLabel(doc, m),
					body:  func() string { return methodText(doc, m) },
					code:  func() string { return m.CodeText },
				})
			}
			add(group)
		}

		// --- 全局变量 ---------------------------------------------------
		globals := &treeNode{
			key:   "globals",
			label: fmt.Sprintf("全局变量 (%d)", len(code.GlobalVariables)),
			body:  func() string { return variableGroupText(doc, "全局变量", code.GlobalVariables) },
		}
		for j := range code.GlobalVariables {
			v := code.GlobalVariables[j]
			globals.children = append(globals.children, &treeNode{
				key:   fmt.Sprintf("global.%d", v.Id),
				label: variableLabel(doc, v),
				body:  func() string { return variableText(doc, v) },
			})
		}
		add(globals)

		// --- 数据类型 ---------------------------------------------------
		structs := &treeNode{
			key:   "structs",
			label: fmt.Sprintf("数据类型 (%d)", len(code.Structs)),
			body:  func() string { return structsOverviewText(doc) },
		}
		for j := range code.Structs {
			s := &code.Structs[j]
			members := &treeNode{
				key:   fmt.Sprintf("struct.%d", s.Id),
				label: structLabel(doc, s),
				body:  func() string { return structText(doc, s) },
			}
			for k := range s.Members {
				v := s.Members[k]
				members.children = append(members.children, &treeNode{
					key:   fmt.Sprintf("struct.%d.var.%d", s.Id, v.Id),
					label: variableLabel(doc, v),
					body:  func() string { return variableText(doc, v) },
				})
			}
			structs.children = append(structs.children, members)
		}
		add(structs)

		// --- DLL命令 ----------------------------------------------------
		dlls := &treeNode{
			key:   "dlls",
			label: fmt.Sprintf("DLL命令 (%d)", len(code.DllDeclares)),
			body:  func() string { return dllsOverviewText(doc) },
		}
		for j := range code.DllDeclares {
			dll := &code.DllDeclares[j]
			node := &treeNode{
				key:   fmt.Sprintf("dll.%d", dll.Id),
				label: dllLabel(doc, dll),
				body:  func() string { return dllText(doc, dll) },
			}
			for k := range dll.Parameters {
				v := dll.Parameters[k]
				node.children = append(node.children, &treeNode{
					key:   fmt.Sprintf("dll.%d.param.%d", dll.Id, v.Id),
					label: variableLabel(doc, v),
					body:  func() string { return variableText(doc, v) },
				})
			}
			dlls.children = append(dlls.children, node)
		}
		add(dlls)
	}

	// --- 常量（文本 / 图片 / 声音）-------------------------------------
	constants := &treeNode{
		key:   "consts",
		label: "常量",
		body:  func() string { return constantsOverviewText(doc) },
	}
	if res := doc.Resource; res != nil {
		addConstantGroup := func(key, name string, list []epl.Constant) {
			group := &treeNode{
				key:   key,
				label: fmt.Sprintf("%s (%d)", name, len(list)),
				body:  func() string { return constantGroupText(name, list) },
			}
			for i := range list {
				c := &list[i]
				node := &treeNode{
					key:   fmt.Sprintf("const.%d", c.Id),
					label: constantLabel(doc, c),
					body:  func() string { return constantText(doc, c) },
				}
				if c.Kind == epl.ConstantImage && len(c.Bytes) > 0 {
					node.image = c
				}
				group.children = append(group.children, node)
			}
			constants.children = append(constants.children, group)
		}
		addConstantGroup("consts.text", "文本常量", res.TextConstants())
		addConstantGroup("consts.image", "图片常量", res.Images())
		addConstantGroup("consts.sound", "声音常量", res.Sounds())
	} else {
		add(&treeNode{key: "consts", label: "常量", body: func() string { return "（文件中没有程序资源段）" }})
		constants = nil
	}
	if constants != nil {
		add(constants)
	}

	// --- 窗口 -----------------------------------------------------------
	if res := doc.Resource; res != nil {
		forms := &treeNode{
			key:   "forms",
			label: fmt.Sprintf("窗口 (%d)", len(res.Forms)),
			body:  func() string { return formsOverviewText(doc) },
		}
		for i := range res.Forms {
			form := &res.Forms[i]
			children := make([]*treeNode, 0, 2)

			var controls, menus []epl.FormElement
			for j := range form.Elements {
				if form.Elements[j].Kind == "菜单" {
					menus = append(menus, form.Elements[j])
				} else {
					controls = append(controls, form.Elements[j])
				}
			}
			if len(controls) > 0 {
				group := &treeNode{
					key:   fmt.Sprintf("form.%d.controls", form.Id),
					label: fmt.Sprintf("控件 (%d)", len(controls)),
					body:  func() string { return formElementGroupText(doc, "控件", controls) },
				}
				for j := range controls {
					e := controls[j]
					group.children = append(group.children, &treeNode{
						key:   fmt.Sprintf("form.%d.control.%d", form.Id, e.Id),
						label: formElementLabel(doc, &e),
						body:  func() string { return formElementText(doc, &e) },
					})
				}
				children = append(children, group)
			}
			if len(menus) > 0 {
				group := &treeNode{
					key:   fmt.Sprintf("form.%d.menus", form.Id),
					label: fmt.Sprintf("菜单 (%d)", len(menus)),
					body:  func() string { return formElementGroupText(doc, "菜单", menus) },
				}
				for j := range menus {
					e := menus[j]
					group.children = append(group.children, &treeNode{
						key:   fmt.Sprintf("form.%d.menu.%d", form.Id, e.Id),
						label: formElementLabel(doc, &e),
						body:  func() string { return formElementText(doc, &e) },
					})
				}
				children = append(children, group)
			}
			forms.children = append(forms.children, &treeNode{
				key:      fmt.Sprintf("form.%d", form.Id),
				label:    formLabel(doc, form),
				children: children,
				body:     func() string { return formText(doc, form) },
			})
		}
		add(forms)
	}

	// --- 依赖模块 -------------------------------------------------------
	deps := &treeNode{
		key:   "deps",
		label: fmt.Sprintf("依赖模块 (%d)", len(doc.Dependencies)),
		body:  func() string { return dependenciesOverviewText(doc) },
	}
	for i := range doc.Dependencies {
		dep := &doc.Dependencies[i]
		deps.children = append(deps.children, &treeNode{
			key:   fmt.Sprintf("dep.%d", i),
			label: dependencyLabel(dep),
			body:  func() string { return dependencyText(dep) },
		})
	}
	add(deps)

	// --- 支持库（可选，但对 .ec 模块很有用）-----------------------------
	if code := doc.Code; code != nil && len(code.Libraries) > 0 {
		libs := &treeNode{
			key:   "libs",
			label: fmt.Sprintf("支持库 (%d)", len(code.Libraries)),
			body:  func() string { return librariesOverviewText(doc) },
		}
		for i := range code.Libraries {
			lib := &code.Libraries[i]
			libs.children = append(libs.children, &treeNode{
				key:   fmt.Sprintf("lib.%d", lib.Index),
				label: libLabel(lib),
				body:  func() string { return libraryText(lib) },
			})
		}
		add(libs)
	}

	// --- 其它可选信息 ---------------------------------------------------
	if extra := optionalInfoTree(doc); extra != nil && len(extra.children) > 0 {
		add(extra)
	}

	// --- 解析警告 -------------------------------------------------------
	if len(doc.Warnings) > 0 {
		warnings := &treeNode{
			key:   "warnings",
			label: fmt.Sprintf("解析警告 (%d)", len(doc.Warnings)),
			body:  func() string { return warningsText(doc) },
		}
		for i, w := range doc.Warnings {
			warning := w
			warnings.children = append(warnings.children, &treeNode{
				key:   fmt.Sprintf("warning.%d", i),
				label: fmt.Sprintf("警告 %d", i+1),
				body:  func() string { return warning },
			})
		}
		add(warnings)
	}

	index := make(map[string]*treeNode)
	var walk func(n *treeNode)
	walk = func(n *treeNode) {
		index[n.key] = n
		for _, child := range n.children {
			walk(child)
		}
	}
	walk(root)
	return root, index
}

// defaultOpen returns the nodes expanded when a project is loaded. Big
// collections, such as the 1779 subprograms of the reference project, start
// collapsed.
func defaultOpen() map[string]bool {
	return map[string]bool{
		"root":     true,
		"info":     true,
		"consts":   true,
		"deps":     true,
		"warnings": true,
	}
}

// --- Detail text ---------------------------------------------------------

// textBuilder writes the right-hand detail text. Trailing blank lines are
// trimmed by result.
type textBuilder struct {
	b strings.Builder
}

func (t *textBuilder) line(format string, args ...any) {
	fmt.Fprintf(&t.b, format, args...)
	t.b.WriteByte('\n')
}

func (t *textBuilder) blank() { t.b.WriteByte('\n') }

func (t *textBuilder) kv(key string, format string, args ...any) {
	fmt.Fprintf(&t.b, "%s：%s\n", key, fmt.Sprintf(format, args...))
}

func (t *textBuilder) result() string {
	return strings.TrimRight(t.b.String(), "\n")
}

// --- Small formatting helpers -------------------------------------------

func displayFileName(doc *epl.Document) string {
	if doc == nil || doc.Path == "" {
		return "（未打开的项目）"
	}
	return filepath.Base(doc.Path)
}

func formatFileSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d 字节", n)
	}
	value := float64(n)
	units := []string{"KiB", "MiB", "GiB"}
	for _, u := range units {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%d 字节 (%.1f %s)", n, value, u)
		}
	}
	return fmt.Sprintf("%d 字节", n)
}

func formatTime(t time.Time) string {
	if t.IsZero() || t.Year() < 1601 {
		return "未知"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

func methodName(doc *epl.Document, m *epl.MethodInfo) string {
	if m == nil {
		return "（未知子程序）"
	}
	return nameOrID(doc, m.Name, m.Id)
}

func nameOrID(doc *epl.Document, name string, id int) string {
	if name != "" {
		return name
	}
	if doc != nil {
		if resolved := doc.UserName(id); resolved != "" {
			return resolved
		}
	}
	return fmt.Sprintf("0x%08X", uint32(id))
}

func methodLabel(doc *epl.Document, m *epl.MethodInfo) string {
	name := methodName(doc, m)
	var marks []string
	if m.Public {
		marks = append(marks, "公开")
	}
	if m.Hidden {
		marks = append(marks, "隐藏")
	}
	if len(marks) > 0 {
		return fmt.Sprintf("%s  [%s]", name, strings.Join(marks, ","))
	}
	return name
}

func methodReturnType(doc *epl.Document, m *epl.MethodInfo) string {
	if m == nil {
		return "无返回值"
	}
	if m.ReturnTypeName != "" {
		return m.ReturnTypeName
	}
	if doc != nil {
		if name := doc.DataTypeName(m.ReturnDataType); name != "" {
			return name
		}
	}
	if m.ReturnDataType == 0 {
		return "无返回值"
	}
	return fmt.Sprintf("类型 #%d", m.ReturnDataType)
}

func classLabel(doc *epl.Document, c *epl.ClassInfo) string {
	return nameOrID(doc, c.Name, c.Id)
}

func structLabel(doc *epl.Document, s *epl.StructInfo) string {
	return nameOrID(doc, s.Name, s.Id)
}

func dllLabel(doc *epl.Document, d *epl.DllDeclare) string {
	return nameOrID(doc, d.Name, d.Id)
}

func constantLabel(doc *epl.Document, c *epl.Constant) string {
	return nameOrID(doc, c.Name, c.Id)
}

func formLabel(doc *epl.Document, f *epl.Form) string {
	return nameOrID(doc, f.Name, f.Id)
}

func dependencyLabel(d *epl.ECDependency) string {
	if d.Name != "" {
		return d.Name
	}
	if d.Path != "" {
		return filepath.Base(d.Path)
	}
	return "（未命名模块）"
}

func libLabel(l *epl.LibraryRef) string {
	if l.Name != "" {
		return l.Name
	}
	if l.FileName != "" {
		return l.FileName
	}
	return fmt.Sprintf("支持库 #%d", l.Index)
}

func variableDisplayName(doc *epl.Document, v epl.Variable) string {
	return nameOrID(doc, v.Name, v.Id)
}

func variableLabel(doc *epl.Document, v epl.Variable) string {
	return fmt.Sprintf("%s：%s", variableDisplayName(doc, v), variableTypeName(doc, v))
}

func variableTypeName(doc *epl.Document, v epl.Variable) string {
	if v.TypeName != "" {
		return v.TypeName
	}
	if doc != nil {
		if name := doc.DataTypeName(v.DataType); name != "" {
			return name
		}
	}
	return fmt.Sprintf("类型 #%d", v.DataType)
}

func variableKindName(kind string) string {
	switch kind {
	case "local":
		return "局部变量"
	case "parameter":
		return "参数"
	case "global":
		return "全局变量"
	case "class":
		return "程序集变量"
	case "struct":
		return "结构成员"
	case "dll":
		return "DLL参数"
	default:
		return kind
	}
}

func variableMarks(v epl.Variable) string {
	var marks []string
	if v.Public {
		marks = append(marks, "公开")
	}
	if v.Hidden {
		marks = append(marks, "隐藏")
	}
	if v.Static {
		marks = append(marks, "静态")
	}
	if v.ByRef {
		marks = append(marks, "传址")
	}
	if v.Array {
		marks = append(marks, "数组")
	}
	if v.Optional {
		marks = append(marks, "可选")
	}
	return strings.Join(marks, "、")
}

func formatUBounds(ub []int) string {
	parts := make([]string, len(ub))
	for i, n := range ub {
		parts[i] = fmt.Sprintf("%d", n)
	}
	return "[" + strings.Join(parts, "][") + "]"
}

func formElementLabel(doc *epl.Document, e *epl.FormElement) string {
	name := e.Name
	if name == "" {
		name = fmt.Sprintf("控件 0x%08X", uint32(e.Id))
	}
	if e.Kind == "菜单" {
		return strings.Repeat("　", int(e.Level)) + name
	}
	return fmt.Sprintf("%s  [%s]", name, e.Kind)
}

// describeBlob guesses the format of an embedded image or sound resource. The
// browser never decodes or plays a resource itself beyond showing a picture.
func describeBlob(data []byte) string {
	switch {
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "PNG 图片"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "JPEG 图片"
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "GIF 图片"
	case len(data) >= 2 && string(data[:2]) == "BM":
		return "BMP 图片"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "WebP 图片"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE":
		return "WAV 声音"
	case len(data) >= 4 && string(data[:4]) == "OggS":
		return "OGG 声音"
	case len(data) >= 3 && string(data[:3]) == "ID3":
		return "MP3 声音"
	case len(data) >= 2 && data[0] == 0xFF && data[1]&0xE0 == 0xE0:
		return "MP3 声音"
	case len(data) >= 4 && string(data[:4]) == "RIFF":
		return "RIFF 资源"
	default:
		return "未知格式"
	}
}

// --- File / project information -----------------------------------------

func fileInfoText(doc *epl.Document) string {
	if doc == nil {
		return "（未打开项目）"
	}
	t := &textBuilder{}
	t.line("【文件信息】")
	t.kv("路径", "%s", doc.Path)
	t.kv("文件大小", "%s", formatFileSize(doc.FileSize))
	t.kv("SHA-256", "%s", doc.SHA256)
	t.kv("文件标识", "%s", doc.Magic)
	t.kv("数据段", "%d 个", len(doc.Sections))
	t.blank()
	t.line("【内容统计】")
	classes, methods, globals, structs, dlls := 0, 0, 0, 0, 0
	var libs int
	if code := doc.Code; code != nil {
		classes = len(code.Classes)
		methods = len(code.Methods)
		globals = len(code.GlobalVariables)
		structs = len(code.Structs)
		dlls = len(code.DllDeclares)
		libs = len(code.Libraries)
	}
	forms, textConsts, imageConsts, soundConsts := 0, 0, 0, 0
	if res := doc.Resource; res != nil {
		forms = len(res.Forms)
		textConsts = len(res.TextConstants())
		imageConsts = len(res.Images())
		soundConsts = len(res.Sounds())
	}
	t.kv("程序集", "%d 个", classes)
	t.kv("子程序", "%d 个", methods)
	t.kv("全局变量", "%d 个", globals)
	t.kv("数据类型", "%d 个", structs)
	t.kv("DLL命令", "%d 个", dlls)
	t.kv("支持库", "%d 个", libs)
	t.kv("窗口", "%d 个", forms)
	t.kv("常量", "文本 %d 个 / 图片 %d 个 / 声音 %d 个", textConsts, imageConsts, soundConsts)
	t.kv("依赖模块", "%d 个", len(doc.Dependencies))
	if len(doc.Warnings) > 0 {
		t.kv("解析警告", "%d 条", len(doc.Warnings))
	}
	return t.result()
}

func projectInfoSummaryText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【程序信息】")
	if pc := doc.ProjectConfig; pc != nil {
		t.kv("程序名称", "%s", pc.Name)
		t.kv("版本", "%s", pc.Version)
		t.kv("作者", "%s", pc.Author)
		t.kv("备注", "%s", pc.Description)
	}
	if si := doc.SystemInfo; si != nil {
		t.kv("易语言版本", "%s", si.ESystemVersion)
		t.kv("工程格式", "%s", si.EProjectFormatVersion)
		t.kv("文件类型", "%s", si.FileTypeName)
		t.kv("语言", "%s", si.LanguageName)
	}
	if doc.ProjectConfig == nil && doc.SystemInfo == nil {
		t.line("（文件中没有程序信息段）")
	}
	t.blank()
	t.line("展开左侧的“系统信息”和“用户信息”可以查看全部字段。")
	return t.result()
}

func systemInfoText(si *epl.SystemInfo) string {
	if si == nil {
		return "（没有系统信息段）"
	}
	t := &textBuilder{}
	t.line("【系统信息】")
	t.kv("易语言版本", "%s (%d.%d)", si.ESystemVersion, si.ESystemMajor, si.ESystemMinor)
	t.kv("工程格式版本", "%s (%d.%d)", si.EProjectFormatVersion, si.FormatMajor, si.FormatMinor)
	t.kv("语言", "%d（%s）", si.Language, si.LanguageName)
	t.kv("文件类型", "%d（%s）", si.FileType, si.FileTypeName)
	t.kv("工程类型", "%d", si.ProjectType)
	t.kv("源码工程", "%s", yesNo(si.IsSource))
	t.kv("易模块", "%s", yesNo(si.IsModule))
	return t.result()
}

func projectInfoText(pc *epl.ProjectConfig) string {
	if pc == nil {
		return "（没有用户信息段）"
	}
	t := &textBuilder{}
	t.line("【用户信息】")
	t.kv("程序名称", "%s", pc.Name)
	t.kv("版本", "%s", pc.Version)
	t.kv("作者", "%s", pc.Author)
	t.kv("备注", "%s", pc.Description)
	t.kv("版权", "%s", pc.Copyright)
	t.kv("主页", "%s", pc.Homepage)
	t.kv("电子邮件", "%s", pc.Email)
	t.kv("地址", "%s", pc.Address)
	t.kv("电话", "%s", pc.TelephoneNumber)
	t.kv("传真", "%s", pc.FaxNumber)
	t.kv("邮政编码", "%s", pc.ZipCode)
	t.kv("编译插件", "%s", pc.CompilePlugins)
	t.kv("写出程序版本信息", "%s", yesNo(pc.WriteVersion))
	t.kv("导出公开类方法", "%s", yesNo(pc.ExportPublicClassMethod))
	return t.result()
}

// --- Sections -------------------------------------------------------------

func sectionsOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【段表】")
	t.kv("段数", "%d 个", len(doc.Sections))
	var total int64
	for _, sec := range doc.Sections {
		total += int64(sec.DataLength)
	}
	t.kv("数据总长度", "%s", formatFileSize(total))
	t.blank()
	for i, sec := range doc.Sections {
		state := "已解析"
		if !sec.Parsed {
			state = "未解析"
		}
		t.line("  [%d] %-24s %s  长度 %d 字节  %s", i, sectionDisplayName(sec), sec.KeyHex, sec.DataLength, state)
	}
	t.blank()
	t.line("选择某一段可以查看偏移、校验和与原始数据前缀。")
	return t.result()
}

func sectionText(sec epl.SectionInfo) string {
	t := &textBuilder{}
	t.line("【数据段】")
	t.kv("名称", "%s", sectionDisplayName(sec))
	t.kv("键值", "%s (%d)", sec.KeyHex, sec.Key)
	t.kv("序号", "%d", sec.Index)
	t.kv("可选段", "%s", yesNo(sec.Optional))
	t.kv("头部偏移", "%d (0x%X)", sec.Offset, sec.Offset)
	t.kv("数据偏移", "%d (0x%X)", sec.DataOffset, sec.DataOffset)
	t.kv("数据长度", "%s", formatFileSize(int64(sec.DataLength)))
	t.kv("头部校验和", "0x%08X", sec.InfoChecksum)
	t.kv("数据校验和", "0x%08X", sec.DataChecksum)
	t.kv("保留字段", "%d", sec.ReservedPad)
	t.kv("已解析", "%s", yesNo(sec.Parsed))
	if sec.DataHexPrefix != "" {
		t.kv("数据前缀", "%s", sec.DataHexPrefix)
	}
	return t.result()
}

// --- 程序集 / 子程序 ------------------------------------------------------

func classesOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	var classes []*epl.ClassInfo
	if code := doc.Code; code != nil {
		for i := range code.Classes {
			classes = append(classes, &code.Classes[i])
		}
	}
	t.line("【程序集】")
	t.kv("程序集数", "%d 个", len(classes))
	methodCount := 0
	var free int
	if code := doc.Code; code != nil {
		methodCount = len(code.Methods)
		for i := range code.Methods {
			if code.Methods[i].Class == 0 {
				free++
			}
		}
	}
	t.kv("子程序总数", "%d 个（其中独立子程序 %d 个）", methodCount, free)
	t.blank()
	for _, class := range classes {
		t.line("  %s  [%s]  子程序 %d 个，程序集变量 %d 个",
			classLabel(doc, class), class.IdHex, len(class.Methods), len(class.Variables))
	}
	return t.result()
}

func classText(doc *epl.Document, class *epl.ClassInfo) string {
	if class == nil {
		return "（无此程序集）"
	}
	t := &textBuilder{}
	label := "程序集"
	if class.Form != 0 {
		label = "窗口程序集"
	}
	t.line("【%s】", label)
	t.kv("名称", "%s", classLabel(doc, class))
	t.kv("ID", "%d (%s)", class.Id, class.IdHex)
	t.kv("内存地址", "0x%08X", uint32(class.MemoryAddr))
	if class.Form != 0 {
		formName := ""
		if doc != nil {
			if form := doc.FormByID(class.Form); form != nil {
				formName = formLabel(doc, form)
			}
		}
		t.kv("关联窗口", "%s (0x%08X)", formName, uint32(class.Form))
	}
	if class.BaseClass != 0 {
		t.kv("基类", "%s", nameOrID(doc, "", class.BaseClass))
	}
	if class.Comment != "" {
		t.kv("备注", "%s", class.Comment)
	}
	methods := doc.ClassMethods(class)
	t.blank()
	t.line("【子程序】共 %d 个", len(methods))
	for _, method := range methods {
		if method == nil {
			continue
		}
		t.line("  %s", methodSignature(doc, method))
	}
	if len(class.Variables) > 0 {
		t.blank()
		t.line("【程序集变量】共 %d 个", len(class.Variables))
		for i := range class.Variables {
			t.variable(doc, class.Variables[i])
		}
	}
	return t.result()
}

func methodsOverviewText(title string, methods []*epl.MethodInfo) string {
	t := &textBuilder{}
	t.line("【%s】共 %d 个", title, len(methods))
	t.blank()
	for _, m := range methods {
		if m == nil {
			continue
		}
		t.line("  %s  [%s]", methodName(nil, m), m.IdHex)
	}
	return t.result()
}

// sectionDisplayName returns a section's name, falling back to the name of a
// known section key when the file stores none (the end-of-file section has no
// name of its own).
func sectionDisplayName(sec epl.SectionInfo) string {
	if sec.Name != "" {
		return sec.Name
	}
	return epl.SectionKeyName(sec.Key)
}

func methodText(doc *epl.Document, m *epl.MethodInfo) string {
	if m == nil {
		return "（无此子程序）"
	}
	t := &textBuilder{}
	t.line("【子程序】")
	t.kv("名称", "%s", methodName(doc, m))
	t.kv("ID", "%d (%s)", m.Id, m.IdHex)
	t.kv("内存地址", "0x%08X", uint32(m.MemoryAddr))
	if m.Class != 0 {
		className := ""
		if doc != nil {
			if class := doc.ClassByID(m.Class); class != nil {
				className = classLabel(doc, class)
			}
		}
		t.kv("所属程序集", "%s (0x%08X)", className, uint32(m.Class))
	} else {
		t.kv("所属程序集", "（独立子程序）")
	}
	t.kv("返回类型", "%s", methodReturnType(doc, m))
	t.kv("公开", "%s", yesNo(m.Public))
	t.kv("隐藏", "%s", yesNo(m.Hidden))
	if m.Comment != "" {
		t.kv("备注", "%s", m.Comment)
	}
	t.blank()
	t.line("【声明（IDE 风格）】")
	t.line("  .子程序 %s%s%s", methodName(doc, m), methodReturnSuffix(doc, m), methodVisibilitySuffix(m))
	if len(m.Parameters) == 0 && len(m.Variables) == 0 {
		t.line("  （无参数、无局部变量）")
	}
	if len(m.Parameters) > 0 {
		t.blank()
		t.line("【参数】共 %d 个", len(m.Parameters))
		for i := range m.Parameters {
			t.variable(doc, m.Parameters[i])
		}
	}
	if len(m.Variables) > 0 {
		t.blank()
		t.line("【局部变量】共 %d 个", len(m.Variables))
		for i := range m.Variables {
			t.variable(doc, m.Variables[i])
		}
	}
	cd := m.CodeData
	t.blank()
	t.line("【代码数据】")
	t.line("  行偏移表：%d 字节", cd.LineOffsetSize)
	t.line("  块偏移表：%d 字节", cd.BlockOffsetSize)
	t.line("  子程序引用：%d 字节", cd.MethodReferenceSize)
	t.line("  变量引用：%d 字节", cd.VariableReferenceSize)
	t.line("  常量引用：%d 字节", cd.ConstantReferenceSize)
	t.line("  表达式数据：%d 字节", cd.ExpressionDataSize)
	if m.ParseError != "" {
		t.blank()
		t.line("【解析错误】")
		t.line("%s", m.ParseError)
	} else if m.CodeText == "" {
		t.blank()
		if m.CodeParsed {
			t.line("（空方法体：模块接口占位数据中没有源代码。）")
		} else {
			t.line("（此子程序的代码文本暂未生成。）")
		}
	}
	return t.result()
}

// variable appends one variable's detail lines, indented for a list.
func (t *textBuilder) variable(doc *epl.Document, v epl.Variable) {
	t.line("  %s", variableDisplayName(doc, v))
	t.line("    类型：%s", variableTypeName(doc, v))
	t.line("    种类：%s", variableKindName(v.Type))
	if marks := variableMarks(v); marks != "" {
		t.line("    标志：%s", marks)
	}
	if len(v.UBound) > 0 {
		t.line("    数组上限：%s", formatUBounds(v.UBound))
	}
	if v.Comment != "" {
		t.line("    备注：%s", v.Comment)
	}
}

func variableText(doc *epl.Document, v epl.Variable) string {
	t := &textBuilder{}
	t.line("【变量】")
	t.kv("名称", "%s", variableDisplayName(doc, v))
	t.kv("ID", "%d (%s)", v.Id, v.IdHex)
	t.kv("类型", "%s", variableTypeName(doc, v))
	t.kv("数据类型编号", "%d (0x%08X)", v.DataType, uint32(v.DataType))
	t.kv("种类", "%s", variableKindName(v.Type))
	t.kv("标志", "0x%X", v.Flags)
	if marks := variableMarks(v); marks != "" {
		t.kv("属性", "%s", marks)
	}
	if len(v.UBound) > 0 {
		t.kv("数组上限", "%s", formatUBounds(v.UBound))
	}
	if v.Comment != "" {
		t.kv("备注", "%s", v.Comment)
	}
	return t.result()
}

func variableGroupText(doc *epl.Document, title string, list []epl.Variable) string {
	t := &textBuilder{}
	t.line("【%s】共 %d 个", title, len(list))
	t.blank()
	for i := range list {
		t.variable(doc, list[i])
	}
	if len(list) == 0 {
		t.line("（无）")
	}
	return t.result()
}

// --- 数据类型 / DLL 命令 --------------------------------------------------

func structsOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	var structs []*epl.StructInfo
	if code := doc.Code; code != nil {
		for i := range code.Structs {
			structs = append(structs, &code.Structs[i])
		}
	}
	t.line("【数据类型】")
	t.kv("数量", "%d 个", len(structs))
	t.blank()
	for _, s := range structs {
		t.line("  %s  [%s]  成员 %d 个", structLabel(doc, s), s.IdHex, len(s.Members))
	}
	return t.result()
}

func structText(doc *epl.Document, s *epl.StructInfo) string {
	if s == nil {
		return "（无此数据类型）"
	}
	t := &textBuilder{}
	t.line("【数据类型】")
	t.kv("名称", "%s", structLabel(doc, s))
	t.kv("ID", "%d (%s)", s.Id, s.IdHex)
	t.kv("内存地址", "0x%08X", uint32(s.MemoryAddr))
	t.kv("标志", "0x%X", s.Flags)
	t.kv("公开", "%s", yesNo(s.Public))
	t.kv("隐藏", "%s", yesNo(s.Hidden))
	if s.Comment != "" {
		t.kv("备注", "%s", s.Comment)
	}
	t.blank()
	t.line("【成员】共 %d 个", len(s.Members))
	for i := range s.Members {
		t.variable(doc, s.Members[i])
	}
	return t.result()
}

func dllsOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	var dlls []*epl.DllDeclare
	if code := doc.Code; code != nil {
		for i := range code.DllDeclares {
			dlls = append(dlls, &code.DllDeclares[i])
		}
	}
	t.line("【DLL命令】")
	t.kv("数量", "%d 个", len(dlls))
	t.blank()
	for _, d := range dlls {
		t.line("  %s  [%s]  %s!%s", dllLabel(doc, d), d.IdHex, d.LibraryName, d.EntryPoint)
	}
	return t.result()
}

func dllText(doc *epl.Document, d *epl.DllDeclare) string {
	if d == nil {
		return "（无此DLL命令）"
	}
	t := &textBuilder{}
	t.line("【DLL命令】")
	t.kv("名称", "%s", dllLabel(doc, d))
	t.kv("ID", "%d (%s)", d.Id, d.IdHex)
	t.kv("内存地址", "0x%08X", uint32(d.MemoryAddr))
	t.kv("公开", "%s", yesNo(d.Public))
	t.kv("隐藏", "%s", yesNo(d.Hidden))
	t.kv("返回类型", "%s", d.ReturnTypeName)
	t.kv("库文件名", "%s", d.LibraryName)
	t.kv("入口命令", "%s", d.EntryPoint)
	if d.Comment != "" {
		t.kv("备注", "%s", d.Comment)
	}
	t.blank()
	t.line("【参数】共 %d 个", len(d.Parameters))
	for i := range d.Parameters {
		t.variable(doc, d.Parameters[i])
	}
	return t.result()
}

// --- 常量 ----------------------------------------------------------------

func constantsOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【常量】")
	if doc.Resource == nil {
		t.line("（文件中没有程序资源段）")
		return t.result()
	}
	texts := doc.Resource.TextConstants()
	images := doc.Resource.Images()
	sounds := doc.Resource.Sounds()
	t.kv("常量总数", "%d 个", len(doc.Resource.Constants))
	t.kv("文本/数值常量", "%d 个", len(texts))
	t.kv("图片常量", "%d 个", len(images))
	t.kv("声音常量", "%d 个", len(sounds))
	t.blank()
	t.line("图片常量可以在右侧的详情中预览。")
	return t.result()
}

func constantGroupText(title string, list []epl.Constant) string {
	t := &textBuilder{}
	t.line("【%s】共 %d 个", title, len(list))
	t.blank()
	for i := range list {
		c := &list[i]
		name := c.Name
		if name == "" {
			name = fmt.Sprintf("0x%08X", uint32(c.Id))
		}
		if c.Kind == epl.ConstantImage || c.Kind == epl.ConstantSound {
			t.line("  %s  [%s]  %s", name, c.IdHex, formatFileSize(int64(len(c.Bytes))))
		} else {
			t.line("  %s  [%s]  %s", name, c.IdHex, c.Text)
		}
	}
	return t.result()
}

func constantText(doc *epl.Document, c *epl.Constant) string {
	if c == nil {
		return "（无此常量）"
	}
	t := &textBuilder{}
	t.line("【%s常量】", c.Kind)
	t.kv("名称", "%s", constantLabel(doc, c))
	t.kv("ID", "%d (%s)", c.Id, c.IdHex)
	t.kv("种类", "%s", c.Kind)
	t.kv("标志", "0x%X", c.Flags)
	t.kv("公开", "%s", yesNo(c.Public))
	t.kv("隐藏", "%s", yesNo(c.Hidden))
	t.kv("未检查", "%s", yesNo(c.Unexamined))
	if c.Comment != "" {
		t.kv("备注", "%s", c.Comment)
	}
	switch c.Kind {
	case epl.ConstantImage, epl.ConstantSound:
		t.blank()
		t.kv("数据大小", "%s", formatFileSize(int64(len(c.Bytes))))
		t.kv("数据格式", "%s", describeBlob(c.Bytes))
		t.line("（资源内容只作为数据处理，不会执行。）")
	default:
		t.blank()
		t.kv("值", "%s", constantValueString(c))
	}
	return t.result()
}

func constantValueString(c *epl.Constant) string {
	if c.Text != "" {
		return c.Text
	}
	if c.Value == nil {
		return "（空）"
	}
	return fmt.Sprintf("%v", c.Value)
}

// --- 窗口 / 控件 / 菜单 ---------------------------------------------------

func formsOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	var forms []*epl.Form
	if doc.Resource != nil {
		for i := range doc.Resource.Forms {
			forms = append(forms, &doc.Resource.Forms[i])
		}
	}
	t.line("【窗口】")
	t.kv("数量", "%d 个", len(forms))
	t.blank()
	for _, form := range forms {
		var controls, menus int
		for i := range form.Elements {
			if form.Elements[i].Kind == "菜单" {
				menus++
			} else {
				controls++
			}
		}
		t.line("  %s  [%s]  控件 %d 个，菜单 %d 个", formLabel(doc, form), form.IdHex, controls, menus)
	}
	return t.result()
}

func formText(doc *epl.Document, form *epl.Form) string {
	if form == nil {
		return "（无此窗口）"
	}
	t := &textBuilder{}
	t.line("【窗口】")
	t.kv("名称", "%s", formLabel(doc, form))
	t.kv("ID", "%d (%s)", form.Id, form.IdHex)
	t.kv("内存地址", "0x%08X", uint32(form.MemoryAddr))
	if form.Class != 0 {
		className := ""
		if doc != nil {
			if class := doc.ClassByID(form.Class); class != nil {
				className = classLabel(doc, class)
			}
		}
		t.kv("窗口程序集", "%s (0x%08X)", className, uint32(form.Class))
	}
	if form.Comment != "" {
		t.kv("备注", "%s", form.Comment)
	}
	var controls, menus int
	for i := range form.Elements {
		if form.Elements[i].Kind == "菜单" {
			menus++
		} else {
			controls++
		}
	}
	t.blank()
	t.kv("控件", "%d 个", controls)
	t.kv("菜单", "%d 个", menus)
	t.line("（每个控件与菜单项的详细属性见左侧树的子节点。）")
	return t.result()
}

func formElementGroupText(doc *epl.Document, title string, list []epl.FormElement) string {
	t := &textBuilder{}
	t.line("【%s】共 %d 个", title, len(list))
	t.blank()
	for i := range list {
		e := &list[i]
		name := e.Name
		if name == "" {
			name = fmt.Sprintf("0x%08X", uint32(e.Id))
		}
		if e.Kind == "菜单" {
			t.line("  %s  [%s]  级别 %d", strings.Repeat("　", int(e.Level))+name, e.IdHex, e.Level)
		} else {
			t.line("  %s  [%s]  %dx%d @ (%d,%d)", name, e.IdHex, e.Width, e.Height, e.Left, e.Top)
		}
	}
	return t.result()
}

func formElementText(doc *epl.Document, e *epl.FormElement) string {
	if e == nil {
		return "（无此元素）"
	}
	t := &textBuilder{}
	if e.Kind == "菜单" {
		t.line("【菜单项】")
	} else {
		t.line("【控件】")
	}
	t.kv("名称", "%s", e.Name)
	t.kv("ID", "%d (%s)", e.Id, e.IdHex)
	t.kv("种类", "%s", e.Kind)
	t.kv("数据类型", "%d", e.DataType)
	t.kv("内存地址", "0x%08X", uint32(e.CWndAddress))
	if e.Kind == "菜单" {
		t.kv("菜单文本", "%s", e.Text)
		t.kv("级别", "%d", e.Level)
		t.kv("热键", "%d", e.HotKey)
		t.kv("选中", "%s", yesNo(e.Selected))
		t.kv("可见", "%s", yesNo(e.Visible))
		t.kv("禁用", "%s", yesNo(e.Disable))
		if e.ClickEvent != 0 {
			t.kv("单击事件", "%s", nameOrID(doc, "", e.ClickEvent))
			if doc != nil {
				if m := doc.MethodByID(e.ClickEvent); m != nil {
					t.line("  对应子程序：%s", methodName(doc, m))
				}
			}
		}
	} else {
		t.kv("位置", "(%d, %d)", e.Left, e.Top)
		t.kv("尺寸", "%d × %d", e.Width, e.Height)
		if e.Parent != 0 {
			parentName := ""
			if form := formOfElement(doc, e.Id); form != nil {
				for i := range form.Elements {
					if form.Elements[i].Id == e.Parent {
						parentName = form.Elements[i].Name
						break
					}
				}
			}
			t.kv("父控件", "%s (0x%08X)", parentName, uint32(e.Parent))
		}
		t.kv("可见", "%s", yesNo(e.Visible))
		t.kv("禁用", "%s", yesNo(e.Disable))
		t.kv("Tab 停靠", "%s", yesNo(e.TabStop))
		t.kv("锁定", "%s", yesNo(e.Locked))
		t.kv("Tab 顺序", "%d", e.TabIndex)
		if len(e.Children) > 0 {
			t.line("子控件 IDs：%s", formatIDList(e.Children))
		}
		if e.ExtensionDataSize > 0 {
			t.line("扩展数据：%d 字节", e.ExtensionDataSize)
		}
	}
	if e.Comment != "" {
		t.kv("备注", "%s", e.Comment)
	}
	if len(e.Events) > 0 {
		t.blank()
		t.line("【事件】共 %d 个", len(e.Events))
		for _, ev := range e.Events {
			target := nameOrID(doc, "", ev.MethodID)
			if doc != nil {
				if m := doc.MethodByID(ev.MethodID); m != nil {
					target = methodName(doc, m)
				}
			}
			t.line("  事件 #%d → %s", ev.Index, target)
		}
	}
	return t.result()
}

// formOfElement finds the form that holds an element id. It is used only for
// resolving a parent control's name in the detail text.
func formOfElement(doc *epl.Document, elementID int) *epl.Form {
	if doc == nil || doc.Resource == nil {
		return nil
	}
	for i := range doc.Resource.Forms {
		form := &doc.Resource.Forms[i]
		for j := range form.Elements {
			if form.Elements[j].Id == elementID {
				return form
			}
		}
	}
	return nil
}

func formatIDList(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("0x%08X", uint32(id))
	}
	return strings.Join(parts, ", ")
}

// --- 依赖模块 / 支持库 ----------------------------------------------------

func dependenciesOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【依赖模块】")
	t.kv("数量", "%d 个", len(doc.Dependencies))
	t.blank()
	for i := range doc.Dependencies {
		dep := &doc.Dependencies[i]
		t.line("  %s", dependencyLabel(dep))
		if dep.Path != "" {
			t.line("    路径：%s", dep.Path)
		}
		t.line("    大小：%s", formatFileSize(int64(dep.FileSize)))
	}
	return t.result()
}

func dependencyText(dep *epl.ECDependency) string {
	if dep == nil {
		return "（无此依赖模块）"
	}
	t := &textBuilder{}
	t.line("【依赖模块】")
	t.kv("名称", "%s", dep.Name)
	t.kv("路径", "%s", dep.Path)
	t.kv("文件大小", "%s", formatFileSize(int64(dep.FileSize)))
	t.kv("修改时间", "%s", formatTime(dep.FileModified))
	t.kv("信息版本", "%d", dep.InfoVersion)
	t.kv("重复导出", "%s", yesNo(dep.ReExport))
	t.blank()
	t.line("【定义的 ID 范围】共 %d 段", len(dep.DefinedIds))
	for _, r := range dep.DefinedIds {
		t.line("  起始 0x%08X，数量 %d", uint32(r.Start), r.Count)
	}
	return t.result()
}

func librariesOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【支持库】")
	if doc.Code == nil {
		t.line("（没有程序段）")
		return t.result()
	}
	t.kv("数量", "%d 个", len(doc.Code.Libraries))
	t.blank()
	for i := range doc.Code.Libraries {
		lib := &doc.Code.Libraries[i]
		t.line("  %s  [%s]  版本 %s", libLabel(lib), lib.GUID, lib.Version)
	}
	return t.result()
}

func libraryText(lib *epl.LibraryRef) string {
	if lib == nil {
		return "（无此支持库）"
	}
	t := &textBuilder{}
	t.line("【支持库】")
	t.kv("名称", "%s", lib.Name)
	t.kv("文件名", "%s", lib.FileName)
	t.kv("GUID", "%s", lib.GUID)
	t.kv("版本", "%s", lib.Version)
	t.kv("序号", "%d", lib.Index)
	t.kv("最低命令数", "%d", lib.MinRequiredCmd)
	t.kv("最低数据类型数", "%d", lib.MinRequiredType)
	t.kv("最低常量数", "%d", lib.MinRequiredConst)
	return t.result()
}

// --- 警告 ----------------------------------------------------------------

func warningsText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【解析警告】共 %d 条", len(doc.Warnings))
	t.blank()
	for i, w := range doc.Warnings {
		t.line("  %d. %s", i+1, w)
	}
	if len(doc.Warnings) == 0 {
		t.line("（无警告）")
	}
	return t.result()
}

// --- IDE-style declaration helpers ---------------------------------------

// methodSignature renders a subprogram's signature for lists, e.g.
//
//	ping (host: 文本型) : 整数型
func methodSignature(doc *epl.Document, m *epl.MethodInfo) string {
	if m == nil {
		return "（未知子程序）"
	}
	var params []string
	for i := range m.Parameters {
		v := &m.Parameters[i]
		flags := ""
		if v.ByRef {
			flags += "参考"
		}
		if v.Optional {
			flags += "可空"
		}
		if v.Array {
			flags += "数组"
		}
		part := fmt.Sprintf("%s: %s", variableDisplayName(doc, *v), variableTypeName(doc, *v))
		if flags != "" {
			part += " [" + flags + "]"
		}
		params = append(params, part)
	}
	sig := fmt.Sprintf("%s (%s)", methodName(doc, m), strings.Join(params, ", "))
	if ret := methodDeclReturn(doc, m); ret != "" {
		sig += " : " + ret
	}
	if marks := strings.TrimSpace(methodVisibilitySuffix(m)); marks != "" {
		sig += " [" + strings.TrimPrefix(marks, ", ") + "]"
	}
	return sig
}

// methodReturnSuffix returns ", 类型" for a method's declaration line.
func methodReturnSuffix(doc *epl.Document, m *epl.MethodInfo) string {
	if m == nil {
		return ""
	}
	if ret := methodDeclReturn(doc, m); ret != "" {
		return ", " + ret
	}
	return ""
}

// methodDeclReturn returns a subprogram's declared return type for source-like
// declarations, or "" for no return value (the IDE leaves it out).
func methodDeclReturn(doc *epl.Document, m *epl.MethodInfo) string {
	if m == nil {
		return ""
	}
	if name := doc.DataTypeName(m.ReturnDataType); name != "" {
		return name
	}
	return ""
}

// methodVisibilitySuffix returns ", 公开" / ", 隐藏" for declarations.
func methodVisibilitySuffix(m *epl.MethodInfo) string {
	if m == nil {
		return ""
	}
	var parts []string
	if m.Public {
		parts = append(parts, "公开")
	}
	if m.Hidden {
		parts = append(parts, "隐藏")
	}
	if len(parts) == 0 {
		return ""
	}
	return ", " + strings.Join(parts, ", ")
}

// --- Optional / metadata sections ---------------------------------------

// optionalInfoTree builds the "其它信息" category for optional sections that
// the parser decoded but that do not belong to the main code/resources trees.
func optionalInfoTree(doc *epl.Document) *treeNode {
	root := &treeNode{
		key:   "extra",
		label: "其它信息",
		body:  func() string { return optionalOverviewText(doc) },
	}
	add := func(key, label string, body func() string) {
		root.children = append(root.children, &treeNode{key: key, label: label, body: body})
	}
	if doc.InitEC != nil && (len(doc.InitEC.ECNames) > 0 || len(doc.InitEC.InitMethods) > 0) {
		add("extra.initec", "初始模块", func() string { return initECText(doc) })
	}
	if len(doc.EditorTabs) > 0 {
		add("extra.tabs", fmt.Sprintf("编辑标签页 (%d)", len(doc.EditorTabs)), func() string { return editorTabsText(doc) })
	}
	if len(doc.Folders) > 0 {
		add("extra.folders", fmt.Sprintf("编辑器文件夹 (%d)", len(doc.Folders)), func() string { return foldersText(doc) })
	}
	if len(doc.EventIndices) > 0 {
		add("extra.events", fmt.Sprintf("事件索引 (%d)", len(doc.EventIndices)), func() string { return eventIndicesText(doc) })
	}
	if len(doc.ClassPublicities) > 0 {
		add("extra.classpub", fmt.Sprintf("程序集公开性 (%d)", len(doc.ClassPublicities)), func() string { return classPublicityText(doc) })
	}
	if doc.ConditionalCompile != nil {
		add("extra.conditional", "编译条件", func() string { return conditionalText(doc) })
	}
	if doc.ConfigEx != nil {
		add("extra.configex", "外部文件 / 模块密码", func() string { return configExText(doc) })
	}
	if len(doc.EPackageFiles) > 0 {
		add("extra.epackage", fmt.Sprintf("易包文件 (%d)", len(doc.EPackageFiles)), func() string { return epackageText(doc) })
	}
	if doc.Losable != nil {
		add("extra.losable", "可丢失程序段", func() string { return losableText(doc) })
	}
	return root
}

func optionalOverviewText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【其它信息】")
	t.line("这些是工程中的可选元数据段，不影响代码还原，但能帮助了解工程状态。")
	t.blank()
	t.line("初始模块：%s", yesNo(doc.InitEC != nil))
	t.line("编辑标签页：%d 个", len(doc.EditorTabs))
	t.line("编辑器文件夹：%d 个", len(doc.Folders))
	t.line("事件索引：%d 条", len(doc.EventIndices))
	t.line("程序集公开性记录：%d 条", len(doc.ClassPublicities))
	t.line("编译条件方案：%d 个", schemeCount(doc))
	t.line("外部文件：%d 个", externalFileCount(doc))
	t.line("易包文件：%d 个", len(doc.EPackageFiles))
	t.line("可丢失程序段：%s", yesNo(doc.Losable != nil))
	return t.result()
}

func schemeCount(doc *epl.Document) int {
	if doc.ConditionalCompile == nil {
		return 0
	}
	return len(doc.ConditionalCompile.Schemes)
}

func externalFileCount(doc *epl.Document) int {
	if doc.ConfigEx == nil {
		return 0
	}
	return len(doc.ConfigEx.ExternalFilePaths)
}

func initECText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【初始模块段】")
	t.blank()
	t.line("初始模块：")
	if len(doc.InitEC.ECNames) == 0 {
		t.line("  （无）")
	}
	for _, name := range doc.InitEC.ECNames {
		t.line("  %s", name)
	}
	t.line("初始化方法：")
	if len(doc.InitEC.InitMethods) == 0 {
		t.line("  （无）")
	}
	for _, id := range doc.InitEC.InitMethods {
		name := ""
		if doc != nil {
			name = doc.UserName(id)
		}
		t.line("  %s (0x%08X)", name, uint32(id))
	}
	return t.result()
}

func editorTabsText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【编辑信息段2】共 %d 个标签页", len(doc.EditorTabs))
	t.blank()
	for i, tab := range doc.EditorTabs {
		name := tab.TypeName
		if name == "" {
			name = "未知"
		}
		t.line("  %d. %s  type=%d  数据 %d 字节", i+1, name, tab.TypeID, tab.DataSize)
	}
	return t.result()
}

func foldersText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【编辑过滤器信息段】共 %d 个文件夹", len(doc.Folders))
	t.blank()
	for _, folder := range doc.Folders {
		expand := "折叠"
		if folder.Expand {
			expand = "展开"
		}
		t.line("  %s (key=%d, parent=%d, %s)", folder.Name, folder.Key, folder.ParentKey, expand)
		if len(folder.Children) > 0 {
			t.line("    子项 key：%v", folder.Children)
		}
	}
	return t.result()
}

func eventIndicesText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【辅助信息段1：事件索引】共 %d 条", len(doc.EventIndices))
	t.blank()
	for _, e := range doc.EventIndices {
		formName := ""
		if doc != nil {
			if form := doc.FormByID(e.FormID); form != nil {
				formName = form.Name
			}
		}
		t.line("  窗口 %s (0x%08X)  单元 %d  事件 %d → 方法 %s (0x%08X)",
			formName, uint32(e.FormID), e.UnitID, e.EventID, doc.UserName(e.MethodID), uint32(e.MethodID))
	}
	return t.result()
}

func classPublicityText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【辅助信息段2：程序集公开性】共 %d 条", len(doc.ClassPublicities))
	t.blank()
	for _, p := range doc.ClassPublicities {
		t.line("  %s (0x%08X)  flags=0x%X", doc.UserName(p.Class), uint32(p.Class), p.Flags)
	}
	return t.result()
}

func conditionalText(doc *epl.Document) string {
	t := &textBuilder{}
	cc := doc.ConditionalCompile
	t.line("【编译条件信息段】")
	t.line("启用方案：%d", cc.ActivatedScheme)
	if len(cc.Schemes) == 0 {
		t.line("（没有编译方案）")
		return t.result()
	}
	t.blank()
	for i, scheme := range cc.Schemes {
		t.line("  方案 %d：%s", i+1, scheme.Name)
		if scheme.Features != "" {
			t.line("    特性：%s", scheme.Features)
		}
	}
	return t.result()
}

func configExText(doc *epl.Document) string {
	t := &textBuilder{}
	ce := doc.ConfigEx
	t.line("【辅助信息段3】")
	t.blank()
	t.line("外部文件（%d）：", len(ce.ExternalFilePaths))
	if len(ce.ExternalFilePaths) == 0 {
		t.line("  （无）")
	}
	for _, p := range ce.ExternalFilePaths {
		t.line("  %s", p)
	}
	t.blank()
	if ce.ECPassword != "" {
		t.line("模块加密密码：（已设置，%d 字符）", len([]rune(ce.ECPassword)))
	} else {
		t.line("模块加密密码：（未设置）")
	}
	if ce.ECPasswordTips != "" {
		t.line("密码提示：%s", ce.ECPasswordTips)
	}
	return t.result()
}

func epackageText(doc *epl.Document) string {
	t := &textBuilder{}
	t.line("【易包信息段1】共 %d 个文件", len(doc.EPackageFiles))
	t.blank()
	for i, name := range doc.EPackageFiles {
		if name == "" {
			name = "（非易包子程序）"
		}
		t.line("  %d. %s", i+1, name)
	}
	return t.result()
}

func losableText(doc *epl.Document) string {
	t := &textBuilder{}
	l := doc.Losable
	t.line("【可丢失程序段】")
	t.line("输出文件：%s", l.OutFile)
	t.blank()
	t.line("已删除定义（%d）：", len(l.RemovedDefinitions))
	for _, d := range l.RemovedDefinitions {
		t.line("  %s (0x%08X)  flags=0x%X", d.Name, uint32(d.Id), d.Flags)
	}
	return t.result()
}
