package epl

import "fmt"

// parseSystemInfo decodes 系统信息段.
func parseSystemInfo(r *reader) (*SystemInfo, error) {
	si := &SystemInfo{}
	si.ESystemMajor = int(r.i16())
	si.ESystemMinor = int(r.i16())
	r.i32() // unknown, always 1
	si.Language = int(r.i32())
	si.FormatMajor = int(r.i16())
	si.FormatMinor = int(r.i16())
	si.FileType = int(r.i32())
	r.i32() // unknown
	si.ProjectType = int(r.i32())
	// The writer appends 32 reserved zero bytes. Older files may end here, so
	// tolerate both.
	if r.remaining() > 0 {
		r.skip(r.remaining())
	}
	si.ESystemVersion = fmt.Sprintf("%d.%d", si.ESystemMajor, si.ESystemMinor)
	si.EProjectFormatVersion = fmt.Sprintf("%d.%d", si.FormatMajor, si.FormatMinor)
	si.LanguageName = LanguageName(si.Language)
	switch si.FileType {
	case 1:
		si.FileTypeName = "源码工程 (.e)"
	case 3:
		si.FileTypeName = "易模块 (.ec)"
	default:
		si.FileTypeName = fmt.Sprintf("未知(%d)", si.FileType)
	}
	si.IsSource = si.FileType == 1
	si.IsModule = si.FileType == 3
	return si, nil
}

// charset returns the character set selected by this system info section.
func (si *SystemInfo) charset() *Charset {
	if si == nil {
		return DefaultCharset
	}
	return charsetForLanguage(si.Language)
}

// parseProjectConfig decodes 用户信息段.
func parseProjectConfig(r *reader) (*ProjectConfig, error) {
	pc := &ProjectConfig{}
	pc.Name = r.stringWithLengthPrefix()
	pc.Description = r.stringWithLengthPrefix()
	pc.Author = r.stringWithLengthPrefix()
	pc.ZipCode = r.stringWithLengthPrefix()
	pc.Address = r.stringWithLengthPrefix()
	pc.TelephoneNumber = r.stringWithLengthPrefix()
	pc.FaxNumber = r.stringWithLengthPrefix()
	pc.Email = r.stringWithLengthPrefix()
	pc.Homepage = r.stringWithLengthPrefix()
	pc.Copyright = r.stringWithLengthPrefix()
	pc.Version = fmt.Sprintf("%d.%d.%d.%d", r.i32(), r.i32(), r.i32(), r.i32())
	pc.WriteVersion = r.i32() == 0
	pc.CompilePlugins = r.fixedString(20)
	pc.ExportPublicClassMethod = r.i32() != 0
	r.i32() // unknown
	return pc, nil
}
