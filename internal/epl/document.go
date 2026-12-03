package epl

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

// codeSectionParser is installed by code.go. Keeping it behind a variable lets
// the container/resource parts of the package be built and tested before the
// （much larger）code section parser exists.
var codeSectionParser func(doc *Document, data []byte, cs *Charset) (*CodeSection, error)

// ParseFile reads and parses one .e or .ec file. The caller owns nothing that
// must be closed; the whole file is read into memory because 易语言 projects are
// small (usually well under a few megabytes).
//
// Parsing is read-only: no byte of the file is ever executed.
func ParseFile(path string) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}
	doc, err := ParseBytes(data)
	if err != nil {
		return nil, err
	}
	doc.Path = path
	return doc, nil
}

// ParseBytes parses an in-memory .e / .ec project.
func ParseBytes(data []byte) (doc *Document, err error) {
	defer func() {
		if p := recover(); p != nil {
			if pe, ok := p.(*parseError); ok {
				doc = nil
				err = fmt.Errorf("解析失败: %w", pe)
				return
			}
			panic(p)
		}
	}()

	sections, err := scanSections(data)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	doc = &Document{
		FileSize:    int64(len(data)),
		SHA256:      hex.EncodeToString(sum[:]),
		Magic:       ProjectMagic,
		rawSections: make(map[uint32][]byte, len(sections)),
	}
	for i := range sections {
		doc.Sections = append(doc.Sections, sections[i].info)
		doc.rawSections[sections[i].info.Key] = sections[i].data
	}

	// The system information section decides the character set used by every
	// other section, so it is decoded first.
	cs := DefaultCharset
	for i := range sections {
		if sections[i].info.Key != SectionSystemInfo {
			continue
		}
		var si *SystemInfo
		if e := parseSafely("系统信息段", func() error {
			r := newReader(sections[i].data, DefaultCharset)
			var err error
			si, err = parseSystemInfo(r)
			return err
		}); e != nil {
			doc.Warnings = append(doc.Warnings, fmt.Sprintf("系统信息段解析失败: %v", e))
			break
		}
		doc.SystemInfo = si
		doc.Sections[i].Parsed = true
		cs = si.charset()
		break
	}

	// Decode the remaining sections in file order. A failure in one section is
	// recorded as a warning and does not discard the rest of the project.
	for i := range sections {
		sec := &sections[i]
		key := sec.info.Key
		if key == SectionEndOfFile || key == SectionSystemInfo {
			continue
		}
		parsed, e := parseOneSection(doc, sec.data, key, cs)
		if e != nil {
			doc.Sections[i].Parsed = false
			doc.Warnings = append(doc.Warnings, fmt.Sprintf("%s(0x%08X)解析失败: %v", sec.info.Name, key, e))
			continue
		}
		_ = parsed
		doc.Sections[i].Parsed = true
	}

	if doc.SystemInfo == nil {
		doc.Warnings = append(doc.Warnings, "缺少系统信息段，按 GBK 解码")
	}
	doc.finalize(cs)
	return doc, nil
}

// parseOneSection dispatches one section to its decoder and stores the result
// on the document. It reports an error for malformed payloads.
func parseOneSection(doc *Document, data []byte, key uint32, cs *Charset) (parsed any, err error) {
	err = parseSafely(SectionKeyName(key), func() error {
		switch key {
		case SectionProjectConfig:
			r := newReader(data, cs)
			pc, e := parseProjectConfig(r)
			if e != nil {
				return e
			}
			doc.ProjectConfig = pc
			parsed = pc
		case SectionResource:
			r := newReader(data, cs)
			rs, e := parseResourceSection(r)
			if e != nil {
				return e
			}
			doc.Resource = rs
			parsed = rs
		case SectionCode:
			if codeSectionParser == nil {
				return fmt.Errorf("程序段解析器尚未注册")
			}
			code, e := codeSectionParser(doc, data, cs)
			if e != nil {
				return e
			}
			doc.Code = code
			parsed = code
		case SectionECDependencies:
			r := newReader(data, cs)
			deps, e := parseDependencies(r)
			if e != nil {
				return e
			}
			doc.Dependencies = deps
			parsed = deps
		case SectionInitEC:
			r := newReader(data, cs)
			s, e := parseInitECSection(r)
			if e != nil {
				return e
			}
			doc.InitEC = s
			parsed = s
		case SectionProjectConfigEx:
			r := newReader(data, cs)
			s, e := parseConfigExSection(r)
			if e != nil {
				return e
			}
			doc.ConfigEx = s
			parsed = s
		case SectionConditionalCompile:
			r := newReader(data, cs)
			s, e := parseConditionalSection(r)
			if e != nil {
				return e
			}
			doc.ConditionalCompile = s
			parsed = s
		case SectionFolder:
			r := newReader(data, cs)
			s, e := parseFolderSection(r)
			if e != nil {
				return e
			}
			doc.Folders = s
			parsed = s
		case SectionClassPublicity:
			r := newReader(data, cs)
			s, e := parseClassPublicitySection(r)
			if e != nil {
				return e
			}
			doc.ClassPublicities = s
			parsed = s
		case SectionEventIndices:
			r := newReader(data, cs)
			s, e := parseEventIndicesSection(r)
			if e != nil {
				return e
			}
			doc.EventIndices = s
			parsed = s
		case SectionEditorInfo:
			r := newReader(data, cs)
			s, e := parseEditorInfoSection(r)
			if e != nil {
				return e
			}
			doc.EditorTabs = s
			parsed = s
		case SectionEPackageInfo:
			r := newReader(data, cs)
			s, e := parseEPackageInfoSection(r)
			if e != nil {
				return e
			}
			doc.EPackageFiles = s
			parsed = s
		case SectionLosable:
			r := newReader(data, cs)
			s, e := parseLosableSection(r)
			if e != nil {
				return e
			}
			doc.Losable = s
			parsed = s
		default:
			// Unknown or unsupported section: keep the raw bytes and let the
			// caller show them in the browser.
			doc.Warnings = append(doc.Warnings, fmt.Sprintf("未解析的数据段 %s(0x%08X)", SectionKeyName(key), key))
			return nil
		}
		return nil
	})
	return parsed, err
}

// parseSafely runs fn and converts panics from the decoders into errors.
func parseSafely(what string, fn func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if pe, ok := p.(*parseError); ok {
				err = pe
				return
			}
			err = fmt.Errorf("%s: 内部错误: %v", what, p)
		}
	}()
	return fn()
}

// RawSection returns the raw payload of a section by key, or nil.
func (d *Document) RawSection(key uint32) []byte {
	if d == nil {
		return nil
	}
	return d.rawSections[key]
}
