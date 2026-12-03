package epl

import (
	"fmt"
	"strings"
)

// DumpText returns a human readable tree of the parsed project. It is used by
// the headless `--dump-text` mode and is handy for diffing two projects.
//
// The output is intentionally line based and stable: paths below are not
// followed by trailing spaces, and every section is shown even when it could
// not be decoded.
func (d *Document) DumpText() string {
	if d == nil {
		return ""
	}
	var b strings.Builder
	w := func(format string, args ...any) {
		fmt.Fprintf(&b, format, args...)
		b.WriteByte('\n')
	}
	indent := func(n int) string { return strings.Repeat("  ", n) }

	w("易语言工程: %s", d.Path)
	w("  大小: %d 字节   sha256: %s", d.FileSize, d.SHA256)
	w("  魔数: %s", d.Magic)
	if d.SystemInfo != nil {
		si := d.SystemInfo
		w("  易语言版本: %s   工程格式: %s   类型: %s   编码: %s", si.ESystemVersion, si.EProjectFormatVersion, si.FileTypeName, si.LanguageName)
	}
	if pc := d.ProjectConfig; pc != nil {
		w("")
		w("程序信息:")
		w("%s名称: %s", indent(1), pc.Name)
		w("%s作者: %s", indent(1), pc.Author)
		w("%s版本: %s", indent(1), pc.Version)
		w("%s版权: %s", indent(1), pc.Copyright)
		if pc.Description != "" {
			w("%s备注: %s", indent(1), strings.ReplaceAll(strings.TrimSpace(pc.Description), "\n", " / "))
		}
	}

	w("")
	w("数据段 (%d):", len(d.Sections))
	for _, s := range d.Sections {
		state := "已解析"
		if !s.Parsed {
			state = "未解析/原始数据"
		}
		w("%s%-14s %s  长度 %-7d 偏移 0x%X  %s", indent(1), SectionKeyName(s.Key), s.KeyHex, s.DataLength, s.Offset, state)
	}

	if res := d.Resource; res != nil {
		w("")
		w("窗口 (%d):", len(res.Forms))
		for _, f := range res.Forms {
			w("%s窗口 %q  id=%s 程序集=%s 控件=%d", indent(1), f.Name, f.IdHex, f.ClassHex, len(f.Elements))
			for _, e := range f.Elements {
				if e.Kind == "菜单" {
					w("%s[菜单] %q  文本=%q 级别=%d", indent(2), e.Name, e.Text, e.Level)
				} else {
					w("%s[控件] %q  type=%d 位置=(%d,%d) 大小=%dx%d", indent(2), e.Name, e.DataType, e.Left, e.Top, e.Width, e.Height)
				}
			}
		}
		images, sounds := res.Images(), res.Sounds()
		w("")
		w("常量/资源 (%d): 图片 %d，声音 %d", len(res.Constants), len(images), len(sounds))
		for _, c := range res.Constants {
			switch c.Kind {
			case ConstantImage, ConstantSound:
				w("%s[%s] %q  %d 字节", indent(1), c.Kind, c.Name, c.Size)
			default:
				w("%s[%s] %q = %s", indent(1), c.Kind, c.Name, c.Text)
			}
		}
	}

	if code := d.Code; code != nil {
		w("")
		w("支持库 (%d):", len(code.Libraries))
		for _, lib := range code.Libraries {
			w("%s%s  %s  v%s", indent(1), lib.Name, lib.FileName, lib.Version)
		}
		w("")
		w("程序集 (%d)，子程序 (%d)，全局变量 (%d)，数据类型 (%d)，DLL命令 (%d)",
			len(code.Classes), len(code.Methods), len(code.GlobalVariables), len(code.Structs), len(code.DllDeclares))
		for _, c := range code.Classes {
			w("%s程序集 %q  id=%s  子程序=%d  变量=%d", indent(1), c.Name, c.IdHex, len(c.Methods), len(c.Variables))
			for _, v := range c.Variables {
				w("%s程序集变量 %q : %s", indent(2), v.Name, v.TypeName)
			}
			for _, m := range d.ClassMethods(&c) {
				w("%s子程序 %q  id=%s  返回=%s  参数=%d  局部变量=%d",
					indent(2), m.Name, m.IdHex, m.ReturnTypeName, len(m.Parameters), len(m.Variables))
				if m.CodeText != "" {
					for _, line := range strings.Split(strings.TrimRight(m.CodeText, "\n"), "\n") {
						w("%s%s", indent(4), line)
					}
				} else if m.ParseError != "" {
					w("%s（代码解析失败: %s）", indent(4), m.ParseError)
				}
			}
		}
		if len(code.Methods) > 0 {
			w("")
			w("全部子程序 (%d):", len(code.Methods))
			for _, m := range code.Methods {
				owner := d.UserName(m.Class)
				w("%s%s  id=%s  返回=%s  参数=%d  所属=%s", indent(1), m.Name, m.IdHex, m.ReturnTypeName, len(m.Parameters), owner)
			}
		}
		if len(code.GlobalVariables) > 0 {
			w("")
			w("全局变量 (%d):", len(code.GlobalVariables))
			for _, v := range code.GlobalVariables {
				w("%s%s : %s", indent(1), v.Name, v.TypeName)
			}
		}
		if len(code.Structs) > 0 {
			w("")
			w("数据类型 (%d):", len(code.Structs))
			for _, s := range code.Structs {
				w("%s数据类型 %q 成员=%d", indent(1), s.Name, len(s.Members))
				for _, m := range s.Members {
					w("%s成员 %q : %s", indent(2), m.Name, m.TypeName)
				}
			}
		}
		if len(code.DllDeclares) > 0 {
			w("")
			w("DLL命令 (%d):", len(code.DllDeclares))
			for _, dll := range code.DllDeclares {
				w("%s%s : %s!%s  返回=%s  参数=%d", indent(1), dll.Name, dll.LibraryName, dll.EntryPoint, dll.ReturnTypeName, len(dll.Parameters))
			}
		}
	}

	if len(d.Dependencies) > 0 {
		w("")
		w("依赖模块 (%d):", len(d.Dependencies))
		for _, dep := range d.Dependencies {
			w("%s%s  %s  %d 字节  id 段=%d", indent(1), dep.Name, dep.Path, dep.FileSize, len(dep.DefinedIds))
		}
	}

	if len(d.Warnings) > 0 {
		w("")
		w("警告:")
		for _, warn := range d.Warnings {
			w("%s%s", indent(1), warn)
		}
	}
	return b.String()
}
