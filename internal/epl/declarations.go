package epl

import "fmt"

// This file decodes the declarations of 程序段: classes (程序集), methods
// (子程序), global variables, user-defined structures (数据类型) and DLL
// declarations (DLL命令). The method bodies are kept as raw blobs; code.go's
// text builder decodes them separately.

func parseClasses(r *reader) []ClassInfo {
	var classes []ClassInfo
	r.blocksWithIDAndMemoryAddress(func(id int32, memoryAddress int32) {
		c := ClassInfo{Id: int(id), MemoryAddr: memoryAddress}
		c.IdHex = fmt.Sprintf("0x%08X", uint32(id))
		c.Form = mustI32(r)
		c.BaseClass = mustI32(r)
		c.Name = r.stringWithLengthPrefix()
		c.Comment = r.stringWithLengthPrefix()
		methodCount := mustI32(r)
		if methodCount < 0 || methodCount%4 != 0 {
			r.fail("invalid class method array size %d", methodCount)
		}
		c.Methods = intsFromInt32s(r.int32sWithFixedLength(methodCount / 4))
		c.Variables = parseVariables(r, "class")
		classes = append(classes, c)
	})
	return classes
}

func parseMethods(r *reader) []MethodInfo {
	var methods []MethodInfo
	r.blocksWithIDAndMemoryAddress(func(id int32, memoryAddress int32) {
		m := MethodInfo{Id: int(id), MemoryAddr: memoryAddress}
		m.IdHex = fmt.Sprintf("0x%08X", uint32(id))
		m.Class = mustI32(r)
		if m.Class != 0 {
			m.ClassHex = fmt.Sprintf("0x%08X", uint32(m.Class))
		}
		m.Flags = mustI32(r)
		m.Public = m.Flags&0x8 != 0
		m.Hidden = m.Flags&0x80 != 0
		m.ReturnDataType = mustI32(r)
		m.Name = r.stringWithLengthPrefix()
		m.Comment = r.stringWithLengthPrefix()
		m.Variables = parseVariables(r, "local")
		m.Parameters = parseVariables(r, "parameter")
		m.CodeData = MethodCodeData{
			LineOffset:        r.bytesWithLengthPrefix(),
			BlockOffset:       r.bytesWithLengthPrefix(),
			MethodReference:   r.bytesWithLengthPrefix(),
			VariableReference: r.bytesWithLengthPrefix(),
			ConstantReference: r.bytesWithLengthPrefix(),
			ExpressionData:    r.bytesWithLengthPrefix(),
		}
		m.CodeData.LineOffsetSize = len(m.CodeData.LineOffset)
		m.CodeData.BlockOffsetSize = len(m.CodeData.BlockOffset)
		m.CodeData.MethodReferenceSize = len(m.CodeData.MethodReference)
		m.CodeData.VariableReferenceSize = len(m.CodeData.VariableReference)
		m.CodeData.ConstantReferenceSize = len(m.CodeData.ConstantReference)
		m.CodeData.ExpressionDataSize = len(m.CodeData.ExpressionData)
		methods = append(methods, m)
	})
	return methods
}

// parseVariables decodes the compressed variable table used by classes,
// methods, structures and DLL declarations. kind is one of
// "global", "class", "local", "parameter", "struct", "dll".
func parseVariables(r *reader, kind string) []Variable {
	var vars []Variable
	r.blocksWithIDAndOffset(func(id int32, er *reader) {
		v := Variable{Id: int(id), Type: kind}
		v.IdHex = fmt.Sprintf("0x%08X", uint32(id))
		v.DataType = mustI32(er)
		v.Flags = int(mustI16(er))
		uboundCount := int(er.u8())
		for i := 0; i < uboundCount; i++ {
			v.UBound = append(v.UBound, mustI32(er))
		}
		v.Name = er.cString()
		v.Comment = er.cString()
		applyVariableFlags(&v)
		vars = append(vars, v)
	})
	return vars
}

// applyVariableFlags decodes the flag bits documented by the reference
// implementation for each variable flavor.
func applyVariableFlags(v *Variable) {
	switch v.Type {
	case "global":
		v.Public = v.Flags&0x100 != 0
		v.Hidden = v.Flags&0x200 != 0
	case "local":
		v.Static = v.Flags&0x1 != 0
	case "parameter":
		v.Optional = v.Flags&0x4 != 0
		v.Array = v.Flags&0x8 != 0
		v.ByRef = v.Flags&0x2 != 0
	case "struct":
		v.ByRef = v.Flags&0x2 != 0
	case "dll":
		v.Array = v.Flags&0x8 != 0
		v.ByRef = v.Flags&0x2 != 0
	}
}

func parseStructs(r *reader) []StructInfo {
	var structs []StructInfo
	r.blocksWithIDAndMemoryAddress(func(id int32, memoryAddress int32) {
		s := StructInfo{Id: int(id), MemoryAddr: memoryAddress}
		s.IdHex = fmt.Sprintf("0x%08X", uint32(id))
		s.Flags = mustI32(r)
		s.Public = s.Flags&0x1 != 0
		s.Hidden = s.Flags&0x2 != 0
		s.Name = r.stringWithLengthPrefix()
		s.Comment = r.stringWithLengthPrefix()
		s.Members = parseVariables(r, "struct")
		structs = append(structs, s)
	})
	return structs
}

func parseDllDeclares(r *reader) []DllDeclare {
	var declares []DllDeclare
	r.blocksWithIDAndMemoryAddress(func(id int32, memoryAddress int32) {
		d := DllDeclare{Id: int(id), MemoryAddr: memoryAddress}
		d.IdHex = fmt.Sprintf("0x%08X", uint32(id))
		d.Flags = mustI32(r)
		d.Public = d.Flags&0x2 != 0
		d.Hidden = d.Flags&0x4 != 0
		d.ReturnDataType = mustI32(r)
		d.Name = r.stringWithLengthPrefix()
		d.Comment = r.stringWithLengthPrefix()
		d.LibraryName = r.stringWithLengthPrefix()
		d.EntryPoint = r.stringWithLengthPrefix()
		d.Parameters = parseVariables(r, "dll")
		declares = append(declares, d)
	})
	return declares
}
