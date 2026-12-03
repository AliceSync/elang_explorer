package epl

import (
	"fmt"
	"strconv"
	"strings"
)

// flagHasIcon is set in CodeSection.Flag when 16 unknown bytes precede the
// project icon.
const codeFlagHasIcon = 1

// init registers the code section decoder with the container parser.
func init() {
	codeSectionParser = parseCodeSection
}

// parseCodeSection decodes 程序段. The layout mirrors the non-encrypted *.e
// branch of QIQI.EProjectFile's CodeSection.Parse.
func parseCodeSection(doc *Document, data []byte, cs *Charset) (*CodeSection, error) {
	r := newReader(data, cs)
	r.where = "程序段"
	code := &CodeSection{}
	code.AllocatedIDNum = mustI32(r)
	r.i32() // unknown, confirmed on 易语言 5.71
	minRequiredCmds := r.int32sWithByteSizePrefix()
	minRequiredDataTypes := r.int16sWithByteSizePrefix()
	minRequiredConstants := r.int16sWithByteSizePrefix()
	code.Libraries = parseLibraries(r)
	code.Flag = mustI32(r)
	code.MainMethod = mustI32(r)
	applyCompatibilityInfo(code.Libraries, minRequiredCmds, minRequiredDataTypes, minRequiredConstants)
	if code.Flag&codeFlagHasIcon != 0 {
		r.skip(16) // unknown bytes before the icon
	}
	if icon := r.bytesWithLengthPrefix(); icon != nil {
		code.IconData = icon
		code.IconSize = len(icon)
	}
	code.DebugCommandParameters = r.stringWithLengthPrefix()
	code.Classes = parseClasses(r)
	code.Methods = parseMethods(r)
	code.GlobalVariables = parseVariables(r, "global")
	code.Structs = parseStructs(r)
	code.DllDeclares = parseDllDeclares(r)
	// The reference implementation writes 40 reserved zero bytes at the end.
	if r.remaining() > 0 {
		if r.remaining() != 40 {
			doc.Warnings = append(doc.Warnings, fmt.Sprintf("程序段末尾有 %d 字节未解析数据", r.remaining()))
		}
		r.skip(r.remaining())
	}
	return code, nil
}

// parseLibraries reads the support library table. Each entry is one
// "file\rGUID\rmajor\rminor\rname" string.
func parseLibraries(r *reader) []LibraryRef {
	items := r.stringsWithMfcCount()
	libs := make([]LibraryRef, 0, len(items))
	for i, item := range items {
		parts := strings.Split(item, "\r")
		lib := LibraryRef{Index: i}
		if len(parts) > 0 {
			lib.FileName = parts[0]
		}
		if len(parts) > 1 {
			lib.GUID = parts[1]
		}
		if len(parts) > 2 {
			major, _ := strconv.Atoi(parts[2])
			minor := 0
			if len(parts) > 3 {
				minor, _ = strconv.Atoi(parts[3])
			}
			lib.Version = fmt.Sprintf("%d.%d", major, minor)
		}
		if len(parts) > 4 {
			lib.Name = parts[4]
		}
		libs = append(libs, lib)
	}
	return libs
}

// applyCompatibilityInfo attaches the minimum required command/type/constant
// counts used for support library version checks.
func applyCompatibilityInfo(libs []LibraryRef, cmds []int32, types []int16, constants []int16) {
	for i := range libs {
		if i < len(cmds) {
			libs[i].MinRequiredCmd = int(cmds[i])
		}
		if i < len(types) {
			libs[i].MinRequiredType = int(types[i])
		}
		if i < len(constants) {
			libs[i].MinRequiredConst = int(constants[i])
		}
	}
}
