package epl

import (
	"fmt"
	"regexp"
)

// ID type tags. An 易语言 id is a 32-bit value whose high byte identifies the
// kind of object and whose low 24 bits are the allocation number.
const (
	TypeMethod       = 0x04000000
	TypeGlobal       = 0x05000000
	TypeStaticClass  = 0x09000000
	TypeDll          = 0x0A000000
	TypeClassMember  = 0x15000000
	TypeConstant     = 0x18000000
	TypeFormClass    = 0x19000000
	TypeLocal        = 0x25000000
	TypeImage        = 0x28000000
	TypeStructMember = 0x35000000
	TypeSound        = 0x38000000
	TypeStruct       = 0x41000000
	TypeDllParameter = 0x45000000
	TypeClass        = 0x49000000
	TypeForm         = 0x52000000
	TypeFormSelf     = 0x06000000
	TypeFormControl  = 0x16000000
	TypeFormMenu     = 0x26000000

	MaskNum  = 0x00FFFFFF
	MaskType = -16777216 // 0xFF000000 as int32
)

// Data type ids for the built-in types.
const (
	DataTypeVoid      = 0x00000000
	DataTypeAny       = -2147483648 // 0x80000000
	DataTypeByte      = -2147483391 // 0x80000101
	DataTypeShort     = -2147482879 // 0x80000201
	DataTypeInt       = -2147482367 // 0x80000301
	DataTypeLong      = -2147481855 // 0x80000401
	DataTypeFloat     = -2147481343 // 0x80000501
	DataTypeDouble    = -2147480831 // 0x80000601
	DataTypeBool      = -2147483646 // 0x80000002
	DataTypeDateTime  = -2147483645 // 0x80000003
	DataTypeString    = -2147483644 // 0x80000004
	DataTypeBin       = -2147483643 // 0x80000005
	DataTypeMethodPtr = -2147483642 // 0x80000006
	DataTypeLambda    = -2147483640 // 0x80000008
)

var systemDataTypeNames = map[int]string{
	DataTypeBin:       "字节集",
	DataTypeBool:      "逻辑型",
	DataTypeByte:      "字节型",
	DataTypeDateTime:  "日期时间型",
	DataTypeDouble:    "双精度小数型",
	DataTypeFloat:     "小数型",
	DataTypeInt:       "整数型",
	DataTypeLong:      "长整数型",
	DataTypeMethodPtr: "子程序指针",
	DataTypeShort:     "短整数型",
	DataTypeString:    "文本型",
	DataTypeAny:       "通用型",
	DataTypeLambda:    "条件语句型",
	DataTypeVoid:      "",
}

// idTypePrefix is the fallback prefix for ids without a decoded name.
var idTypePrefix = map[int]string{
	TypeMethod:       "Sub",
	TypeGlobal:       "Global",
	TypeStaticClass:  "Mod",
	TypeDll:          "Dll",
	TypeClassMember:  "Mem",
	TypeFormControl:  "Control",
	TypeFormMenu:     "Menu",
	TypeConstant:     "Const",
	TypeFormClass:    "FormCls",
	TypeLocal:        "Local",
	TypeImage:        "Img",
	TypeSound:        "Sound",
	TypeStructMember: "StructMem",
	TypeStruct:       "Struct",
	TypeDllParameter: "DllParam",
	TypeClass:        "Cls",
	TypeForm:         "Form",
}

// debugCommentRegex matches the synthetic comments the IDE stores for
// anonymously named objects, e.g. "_-@M<SomeName>".
var debugCommentRegex = regexp.MustCompile(`^_-@[MS]<([^<>]+)>$`)

// parseDebugComment extracts a symbol name from an IDE debug comment.
func parseDebugComment(comment string) string {
	if m := debugCommentRegex.FindStringSubmatch(comment); m != nil {
		return m[1]
	}
	return ""
}

// nameMaps caches the id -> name mapping of one document.
type nameMaps struct {
	user          map[int]string
	methodToClass map[int]int
	libs          []LibraryRef
}

// finalize builds the id/type name maps and renders method code text when a
// renderer has been registered.
func (d *Document) finalize(cs *Charset) {
	nm := &nameMaps{
		user:          make(map[int]string),
		methodToClass: make(map[int]int),
	}
	d.names = nm
	if code := d.Code; code != nil {
		nm.libs = code.Libraries
		for i := range code.Methods {
			m := &code.Methods[i]
			name := m.Name
			if name == "" {
				name = parseDebugComment(m.Comment)
			}
			if name != "" {
				nm.user[m.Id] = name
			}
			for j := range m.Parameters {
				nm.user[m.Parameters[j].Id] = m.Parameters[j].Name
			}
			for j := range m.Variables {
				nm.user[m.Variables[j].Id] = m.Variables[j].Name
			}
			m.ReturnTypeName = d.DataTypeName(m.ReturnDataType)
		}
		for i := range code.DllDeclares {
			dll := &code.DllDeclares[i]
			nm.user[dll.Id] = dll.Name
			for j := range dll.Parameters {
				nm.user[dll.Parameters[j].Id] = dll.Parameters[j].Name
				dll.Parameters[j].TypeName = d.DataTypeName(dll.Parameters[j].DataType)
			}
			dll.ReturnTypeName = d.DataTypeName(dll.ReturnDataType)
		}
		for i := range code.Classes {
			c := &code.Classes[i]
			for _, methodID := range c.Methods {
				nm.methodToClass[methodID] = c.Id
			}
			name := c.Name
			if name == "" {
				name = parseDebugComment(c.Comment)
			}
			if name != "" {
				nm.user[c.Id] = name
			}
			for j := range c.Variables {
				nm.user[c.Variables[j].Id] = c.Variables[j].Name
				c.Variables[j].TypeName = d.DataTypeName(c.Variables[j].DataType)
			}
		}
		for i := range code.Structs {
			s := &code.Structs[i]
			nm.user[s.Id] = s.Name
			for j := range s.Members {
				nm.user[s.Members[j].Id] = s.Members[j].Name
				s.Members[j].TypeName = d.DataTypeName(s.Members[j].DataType)
			}
		}
		for i := range code.GlobalVariables {
			v := &code.GlobalVariables[i]
			nm.user[v.Id] = v.Name
			v.TypeName = d.DataTypeName(v.DataType)
		}
		if code.MainMethod != 0 {
			nm.user[code.MainMethod] = "_启动子程序"
			for k, v := range nm.user {
				if v == "" {
					delete(nm.user, k)
				}
			}
		}
	}
	if res := d.Resource; res != nil {
		for i := range res.Constants {
			nm.user[res.Constants[i].Id] = res.Constants[i].Name
		}
		for i := range res.Forms {
			f := &res.Forms[i]
			nm.user[f.Id] = f.Name
			for j := range f.Elements {
				nm.user[f.Elements[j].Id] = f.Elements[j].Name
			}
		}
	}
	if d.Losable != nil {
		for _, item := range d.Losable.RemovedDefinitions {
			if _, ok := nm.user[item.Id]; !ok {
				nm.user[item.Id] = item.Name
			}
		}
	}
	// Render method bodies after names are available so that the text can use
	// the real identifiers. The renderer is registered in codetext.go.
	if codeTextBuilder != nil && d.Code != nil {
		for i := range d.Code.Methods {
			m := &d.Code.Methods[i]
			text, err := codeTextBuilder(d, m, cs)
			if err != nil {
				m.ParseError = err.Error()
				continue
			}
			m.CodeText = text
		}
	}
}

// UserName returns the human readable name of an id, falling back to a stable
// synthetic name like _Sub_0x000123.
func (d *Document) UserName(id int) string {
	if d != nil && d.names != nil {
		if name, ok := d.names.user[id]; ok {
			return name
		}
	}
	typ := id & MaskType
	if prefix, ok := idTypePrefix[typ]; ok {
		return fmt.Sprintf("_%s_0x%06X", prefix, id&MaskNum)
	}
	if typ == TypeFormSelf {
		return ""
	}
	return fmt.Sprintf("_User_0x%08X", uint32(id))
}

// LibCmdName resolves a support library command name. This parser does not
// load .fne files (they are Windows binaries and out of scope), so it always
// falls back to a stable placeholder.
func (d *Document) LibCmdName(lib, id int) string {
	if d != nil && d.names != nil && lib >= 0 && lib < len(d.names.libs) {
		return fmt.Sprintf("%s::_Cmd%d", d.names.libs[lib].Name, id)
	}
	return fmt.Sprintf("_Lib%dCmd%d", lib, id)
}

// LibTypeName resolves a support library data type name.
func (d *Document) LibTypeName(lib, id int) string {
	if d != nil && d.names != nil && lib >= 0 && lib < len(d.names.libs) {
		return fmt.Sprintf("%s::_Type%d", d.names.libs[lib].Name, id)
	}
	return fmt.Sprintf("_Lib%dType%d", lib, id)
}

// LibConstName resolves a support library constant name.
func (d *Document) LibConstName(lib, id int) string {
	if d != nil && d.names != nil && lib >= 0 && lib < len(d.names.libs) {
		return fmt.Sprintf("%s::_Const%d", d.names.libs[lib].Name, id)
	}
	return fmt.Sprintf("_Lib%dConst%d", lib, id)
}

// LibTypeMemberName resolves a member of a support library data type.
func (d *Document) LibTypeMemberName(lib, typeID, memberID int) string {
	if d != nil && d.names != nil && lib >= 0 && lib < len(d.names.libs) {
		return fmt.Sprintf("%s::_Type%d_Member%d", d.names.libs[lib].Name, typeID, memberID)
	}
	return fmt.Sprintf("_Lib%dType%dMem%d", lib, typeID, memberID)
}

// MethodClassID returns the owning class id of a method, or 0 when unknown.
func (d *Document) MethodClassID(methodID int) int {
	if d == nil || d.names == nil {
		return 0
	}
	return d.names.methodToClass[methodID]
}

// DataTypeName returns the display name of a data type id: a built-in type, a
// support library type, or a user defined type (structure/class).
func (d *Document) DataTypeName(id int) string {
	if name, ok := systemDataTypeNames[id]; ok {
		return name
	}
	if isLibDataType(id) {
		lib := id>>16 - 1
		typ := int(int16(id)) - 1
		return d.LibTypeName(int(lib), typ)
	}
	return d.UserName(id)
}

// isLibDataType reports whether id belongs to a support library.
func isLibDataType(id int) bool {
	return uint32(id)&0xFF000000 == 0 && id != DataTypeVoid
}

// codeTextBuilder is installed by codetext.go once the codedata package is
// available. It renders one method body.
var codeTextBuilder func(doc *Document, m *MethodInfo, cs *Charset) (string, error)
