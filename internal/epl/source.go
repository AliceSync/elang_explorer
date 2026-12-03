package epl

import (
	"fmt"
	"strings"
)

// SourceText renders the whole project as text code in the style of the
// 易语言 IDE / e2txt: a `.版本` header, then program sets (程序集), subprograms
// (子程序) with their parameter and local variable declarations and decoded
// bodies, then user data types (数据类型), DLL commands (DLL命令) and constants
// (常量).
//
// The output is for reading (and diffing), not for round-tripping: placeholder
// names for support-library commands/constants are kept as such. The body of a
// method comes from the statement tree renderer; methods whose code data is an
// empty module-interface placeholder simply have no statements.
func (d *Document) SourceText() string {
	if d == nil {
		return ""
	}
	var b strings.Builder
	line := func(format string, args ...any) {
		fmt.Fprintf(&b, format, args...)
		b.WriteByte('\n')
	}
	comment := func(format string, args ...any) {
		fmt.Fprintf(&b, "' "+format+"\n", args...)
	}

	line(".版本 2")
	comment("由 elang-explorer 解析生成，只读；占位名 _CmdN/_ConstN 表示未加载对应 .fne 支持库")
	if d.Path != "" {
		comment("文件: %s (%d 字节)", d.Path, d.FileSize)
	}
	if d.SystemInfo != nil {
		comment("易语言 %s，工程格式 %s，%s，%s", d.SystemInfo.ESystemVersion,
			d.SystemInfo.EProjectFormatVersion, d.SystemInfo.FileTypeName, d.SystemInfo.LanguageName)
	}
	if p := d.ProjectConfig; p != nil {
		comment("程序: %s    作者: %s    版本: %s", p.Name, p.Author, p.Version)
		if p.Copyright != "" {
			comment("版权: %s", p.Copyright)
		}
	}
	if code := d.Code; code != nil && len(code.Libraries) > 0 {
		var libs []string
		for _, lib := range code.Libraries {
			libs = append(libs, fmt.Sprintf("%s %s (%s)", lib.Name, lib.Version, lib.FileName))
		}
		comment("支持库: %s", strings.Join(libs, "；"))
	}
	b.WriteByte('\n')

	if code := d.Code; code != nil {
		// Every method of the project belongs to a class or is a free method.
		// Emit each once: class methods through the class, the rest after the
		// classes, in their original order.
		emitted := make(map[int]bool, len(code.Methods))
		for i := range code.Classes {
			class := &code.Classes[i]
			d.writeClassSource(&b, class, emitted)
		}
		for i := range code.Methods {
			m := &code.Methods[i]
			if emitted[m.Id] {
				continue
			}
			d.writeMethodSource(&b, m)
			emitted[m.Id] = true
		}
		for i := range code.Structs {
			d.writeStructSource(&b, &code.Structs[i])
		}
		for i := range code.DllDeclares {
			d.writeDllSource(&b, &code.DllDeclares[i])
		}
	}

	if d.Resource != nil && len(d.Resource.Constants) > 0 {
		b.WriteByte('\n')
		for i := range d.Resource.Constants {
			d.writeConstantSource(&b, &d.Resource.Constants[i])
		}
	}

	if len(d.Dependencies) > 0 {
		b.WriteByte('\n')
		for _, dep := range d.Dependencies {
			comment("依赖模块: %s (%s)", dep.Name, dep.Path)
		}
	}
	return b.String()
}

// SourceTextForClass renders one program set in the same text-code style.
func (d *Document) SourceTextForClass(class *ClassInfo) string {
	if d == nil || class == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(".版本 2\n")
	d.writeClassSource(&b, class, map[int]bool{})
	return b.String()
}

func (d *Document) writeClassSource(b *strings.Builder, class *ClassInfo, emitted map[int]bool) {
	fmt.Fprintf(b, "\n.程序集 %s", d.displayName(class.Name, class.Id))
	if class.Comment != "" {
		fmt.Fprintf(b, "  ' %s", oneLine(class.Comment))
	}
	b.WriteByte('\n')
	for i := range class.Variables {
		v := &class.Variables[i]
		fmt.Fprintf(b, ".程序集变量 %s, %s%s\n", d.displayName(v.Name, v.Id), d.DataTypeName(v.DataType), variableFlags(v))
	}
	for _, id := range class.Methods {
		m := d.MethodByID(id)
		if m == nil || emitted[id] {
			continue
		}
		d.writeMethodSource(b, m)
		emitted[id] = true
	}
}

func (d *Document) writeMethodSource(b *strings.Builder, m *MethodInfo) {
	fmt.Fprintf(b, "\n.子程序 %s", d.displayName(m.Name, m.Id))
	if ret := d.DataTypeName(m.ReturnDataType); ret != "" {
		fmt.Fprintf(b, ", %s", ret)
	}
	var marks []string
	if m.Public {
		marks = append(marks, "公开")
	}
	if m.Hidden {
		marks = append(marks, "隐藏")
	}
	for _, mark := range marks {
		fmt.Fprintf(b, ", %s", mark)
	}
	if m.Comment != "" {
		fmt.Fprintf(b, "  ' %s", oneLine(m.Comment))
	}
	b.WriteByte('\n')
	for i := range m.Parameters {
		v := &m.Parameters[i]
		fmt.Fprintf(b, ".参数 %s, %s%s\n", d.displayName(v.Name, v.Id), d.DataTypeName(v.DataType), variableFlags(v))
	}
	for i := range m.Variables {
		v := &m.Variables[i]
		fmt.Fprintf(b, ".局部变量 %s, %s%s\n", d.displayName(v.Name, v.Id), d.DataTypeName(v.DataType), variableFlags(v))
	}
	if m.CodeText != "" {
		// Normalise line endings: editor buffers and text-code output use LF,
		// while unexamined statements keep the IDE's CRLF bytes verbatim.
		code := strings.ReplaceAll(m.CodeText, "\r\n", "\n")
		code = strings.ReplaceAll(code, "\r", "\n")
		b.WriteString(code)
		b.WriteByte('\n')
	}
	if m.ParseError != "" {
		fmt.Fprintf(b, "' 代码解析失败: %s\n", oneLine(m.ParseError))
	}
}

func (d *Document) writeStructSource(b *strings.Builder, s *StructInfo) {
	fmt.Fprintf(b, "\n.数据类型 %s", d.displayName(s.Name, s.Id))
	if s.Public {
		b.WriteString(", 公开")
	}
	if s.Comment != "" {
		fmt.Fprintf(b, "  ' %s", oneLine(s.Comment))
	}
	b.WriteByte('\n')
	for i := range s.Members {
		v := &s.Members[i]
		fmt.Fprintf(b, ".成员 %s, %s%s\n", d.displayName(v.Name, v.Id), d.DataTypeName(v.DataType), variableFlags(v))
	}
}

func (d *Document) writeDllSource(b *strings.Builder, dll *DllDeclare) {
	fmt.Fprintf(b, "\n.DLL命令 %s", d.displayName(dll.Name, dll.Id))
	if ret := d.DataTypeName(dll.ReturnDataType); ret != "" {
		fmt.Fprintf(b, ", %s", ret)
	}
	fmt.Fprintf(b, ", \"%s\", \"%s\"", dll.LibraryName, dll.EntryPoint)
	if dll.Public {
		b.WriteString(", 公开")
	}
	if dll.Comment != "" {
		fmt.Fprintf(b, "  ' %s", oneLine(dll.Comment))
	}
	b.WriteByte('\n')
	for i := range dll.Parameters {
		v := &dll.Parameters[i]
		fmt.Fprintf(b, ".参数 %s, %s%s\n", d.displayName(v.Name, v.Id), d.DataTypeName(v.DataType), variableFlags(v))
	}
}

func (d *Document) writeConstantSource(b *strings.Builder, c *Constant) {
	fmt.Fprintf(b, ".常量 %s, %s", d.displayName(c.Name, c.Id), constantValueCode(c))
	if c.Public {
		b.WriteString(", 公开")
	}
	if c.Comment != "" {
		fmt.Fprintf(b, "  ' %s", oneLine(c.Comment))
	}
	b.WriteByte('\n')
}

// constantValueCode renders a constant value as text-code.
func constantValueCode(c *Constant) string {
	switch c.Kind {
	case ConstantText:
		text := strings.ReplaceAll(c.Text, "\r\n", "\n")
		text = strings.ReplaceAll(text, "\r", "\n")
		return "“" + text + "”"
	case ConstantNumber:
		return c.Text
	case ConstantBool:
		return c.Text
	case ConstantDate:
		return "[" + c.Text + "]"
	case ConstantImage:
		return fmt.Sprintf("\"<图片资源: %d 字节>\"", c.Size)
	case ConstantSound:
		return fmt.Sprintf("\"<声音资源: %d 字节>\"", c.Size)
	default:
		return "\"\""
	}
}

// variableFlags renders the extra qualifiers of a variable declaration.
func variableFlags(v *Variable) string {
	var parts []string
	switch v.Type {
	case "parameter":
		if v.ByRef {
			parts = append(parts, "参考")
		}
		if v.Optional {
			parts = append(parts, "可空")
		}
		if v.Array {
			parts = append(parts, "数组")
		}
	case "local":
		if v.Static {
			parts = append(parts, "静态")
		}
		if len(v.UBound) > 0 {
			parts = append(parts, "数组")
		}
	case "class", "global":
		if v.Public {
			parts = append(parts, "公开")
		}
		if len(v.UBound) > 0 {
			parts = append(parts, "数组")
		}
	case "struct", "dll":
		if v.ByRef {
			parts = append(parts, "传址")
		}
		if v.Array {
			parts = append(parts, "数组")
		}
	}
	if len(v.UBound) > 0 {
		var bounds []string
		for _, n := range v.UBound {
			if n == 0 {
				bounds = append(bounds, "")
			} else {
				bounds = append(bounds, fmt.Sprintf("%d", n))
			}
		}
		parts = append(parts, "维度: "+strings.Join(bounds, ","))
	}
	if len(parts) == 0 {
		return ""
	}
	return ", " + strings.Join(parts, ", ")
}

// displayName returns a user defined name, or a stable synthetic one.
func (d *Document) displayName(name string, id int) string {
	if name != "" {
		return name
	}
	return d.UserName(id)
}

// oneLine folds a multi-line comment into one line.
func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}
