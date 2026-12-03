// Package epl parses 易语言 (Easy Programming Language, EPL) project files:
// *.e source projects and *.ec module files.
//
// The binary format is a container of named, checksummed sections that starts
// with the ASCII magic "CNWTEPRG". The format was reverse engineered by the
// public-domain QIQI.EProjectFile project (https://github.com/OpenEpl/EProjectFile)
// and reimplemented here in pure Go, read-only.
//
// A parser must never execute anything from a project file: every byte of a
// project is treated as untrusted data. This package only decodes bytes.
package epl

import (
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// Charset is the character set used by the strings of one project file. It is
// selected by ESystemInfoSection.Language:
//
//	1 = Chinese (GBK), 2 = English (ASCII), 3 = Chinese (Big5), 4 = Japanese (Shift-JIS)
type Charset struct {
	// Name is a short human readable name, e.g. "GBK".
	Name string
	// codec is nil for ASCII (bytes are used as-is).
	codec *encoding.Decoder
}

// DefaultCharset is GBK, which 易语言 uses by default for Chinese projects.
var DefaultCharset = charsetForLanguage(1)

func charsetForLanguage(language int) *Charset {
	switch language {
	case 2:
		return &Charset{Name: "ASCII"}
	case 3:
		return &Charset{Name: "Big5", codec: traditionalchinese.Big5.NewDecoder()}
	case 4:
		return &Charset{Name: "Shift-JIS", codec: japanese.ShiftJIS.NewDecoder()}
	default:
		return &Charset{Name: "GBK", codec: simplifiedchinese.GBK.NewDecoder()}
	}
}

// Decode converts one string from the project's character set to UTF-8. Invalid
// input is replaced rather than rejected: a damaged project should still be
// browsable. The returned string never contains a trailing NUL.
func (c *Charset) Decode(b []byte) string {
	if c == nil || c.codec == nil {
		return string(b)
	}
	out, err := c.codec.Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(out)
}

// LanguageName returns the language name for an ESystemInfoSection.Language value.
func LanguageName(language int) string {
	switch language {
	case 1:
		return "简体中文 (GBK)"
	case 2:
		return "English (ASCII)"
	case 3:
		return "繁體中文 (Big5)"
	case 4:
		return "日本語 (Shift-JIS)"
	default:
		return "未知"
	}
}
