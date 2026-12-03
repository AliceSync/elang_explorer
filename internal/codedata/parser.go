package codedata

import (
	"fmt"
	"math"
)

// parseError is panicked on malformed input and recovered by ParseStatementBlock.
type parseError struct {
	Msg string
	Off int
}

func (e *parseError) Error() string {
	return fmt.Sprintf("代码字节流损坏: %s（偏移 %d / 0x%X）", e.Msg, e.Off, e.Off)
}

// maxParseDepth bounds recursion. Method bodies come from untrusted files;
// without a limit, deeply nested branches or variable chains could exhaust the
// goroutine stack (a fatal error that recover cannot catch).
const maxParseDepth = 2048

type parser struct {
	data   []byte
	pos    int
	depth  int
	decode func([]byte) string
}

func (p *parser) enter() {
	p.depth++
	if p.depth > maxParseDepth {
		p.fail("代码嵌套层数超过上限 %d", maxParseDepth)
	}
}

func (p *parser) leave() { p.depth-- }

func (p *parser) fail(format string, args ...any) {
	panic(&parseError{Msg: fmt.Sprintf(format, args...), Off: p.pos})
}

func (p *parser) eof() bool { return p.pos >= len(p.data) }

func (p *parser) readByte() byte {
	if p.eof() {
		p.fail("意外结束")
	}
	b := p.data[p.pos]
	p.pos++
	return b
}

func (p *parser) peekByte() byte {
	if p.eof() {
		p.fail("意外结束")
	}
	return p.data[p.pos]
}

func (p *parser) readBytes(n int) []byte {
	if n < 0 || p.pos+n > len(p.data) {
		p.fail("需要 %d 字节，剩余 %d", n, len(p.data)-p.pos)
	}
	b := p.data[p.pos : p.pos+n]
	p.pos += n
	return b
}

func (p *parser) readU16() uint16 {
	b := p.readBytes(2)
	return uint16(b[0]) | uint16(b[1])<<8
}

func (p *parser) readI16() int16 { return int16(p.readU16()) }

func (p *parser) readI32() int32 {
	b := p.readBytes(4)
	return int32(uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24)
}

func (p *parser) readF64() float64 {
	b := p.readBytes(8)
	var v uint64
	for i := 7; i >= 0; i-- {
		v = v<<8 | uint64(b[i])
	}
	return math.Float64frombits(v)
}

// readBStr reads a BSTR: int32 length including the trailing NUL, bytes, NUL.
// A zero length means the empty string.
func (p *parser) readBStr() string {
	n := p.readI32()
	if n < 0 {
		p.fail("负的字符串长度 %d", n)
	}
	if n == 0 {
		return ""
	}
	b := p.readBytes(int(n))
	// The length includes the trailing NUL. Match the reference implementation
	// and drop exactly that byte; embedded NULs are kept (callers that need
	// C-string semantics trim them).
	b = b[:len(b)-1]
	return p.decode(b)
}

// knownTypeIDs are the control-flow opcodes recognised by parseStatementBlock,
// sorted as in the reference implementation.
var knownTypeIDs = []byte{0x50, 0x51, 0x52, 0x53, 0x54, 0x55, 0x6A, 0x6B, 0x6C, 0x6D, 0x6E, 0x6F, 0x70, 0x71}

func isKnownTypeID(b byte) bool {
	for _, k := range knownTypeIDs {
		if b == k {
			return true
		}
	}
	return false
}

// parseStatementBlock mirrors CodeDataParser.ParseStatementBlock. It stops at
// (and does not consume) the closing marker of the enclosing construct.
func (p *parser) parseStatementBlock() *StatementBlock {
	p.enter()
	defer p.leave()
	block := &StatementBlock{}
	for {
		var typ byte
		for {
			if p.eof() {
				return block
			}
			typ = p.readByte()
			if isKnownTypeID(typ) {
				break
			}
		}
		switch typ {
		case 0x50, 0x51, 0x52, 0x53, 0x54, 0x6F, 0x71:
			p.pos--
			return block
		case 0x55:
			continue
		case 0x6D:
			block.Statements = append(block.Statements, p.parseSwitchStatement())
			continue
		}
		exp, unexamined, comment, mask := p.parseCallExpression()
		switch typ {
		case 0x70:
			block.Statements = append(block.Statements, p.parseLoopStatement(exp, unexamined, comment, mask))
		case 0x6C:
			block.Statements = append(block.Statements, p.parseIfStatement(exp, unexamined, comment, mask))
		case 0x6B:
			block.Statements = append(block.Statements, p.parseIfElseStatement(exp, unexamined, comment, mask))
		case 0x6A:
			if unexamined != "" {
				block.Statements = append(block.Statements, &UnexaminedStatement{Code: unexamined, Mask: mask})
			} else if exp.LibraryID == -1 {
				block.Statements = append(block.Statements, &ExpressionStatement{Expr: nil, Comment: comment})
			} else {
				block.Statements = append(block.Statements, &ExpressionStatement{Expr: exp, Comment: comment, Mask: mask})
			}
		}
	}
}

func (p *parser) parseSwitchStatement() Statement {
	s := &SwitchStatement{}
	if p.readByte() != 0x6E {
		p.fail("判断语句缺少 0x6E")
	}
	for {
		c := SwitchCase{}
		call, unexamined, comment, mask := p.parseCallExpression()
		c.Condition = firstParam(call)
		c.Unexamined = unexamined
		c.Comment = comment
		c.Mask = mask
		c.Block = p.parseStatementBlock()
		s.Cases = append(s.Cases, c)
		if p.readByte() != 0x53 {
			p.fail("判断分支缺少 0x53")
		}
		var next byte
		if !p.eof() {
			next = p.readByte()
		} else {
			p.fail("判断语句意外结束")
		}
		if next == 0x6E {
			continue
		}
		if next != 0x6F {
			p.fail("判断语句缺少默认分支(0x6F)，得到 0x%02X", next)
		}
		s.DefaultBlock = p.parseStatementBlock()
		if p.readByte() != 0x54 {
			p.fail("判断语句缺少结束标记 0x54")
		}
		p.readByte() // 0x74
		return s
	}
}

func (p *parser) parseIfStatement(exp *CallExpression, unexamined, comment string, mask bool) Statement {
	s := &IfStatement{
		Condition:  firstParam(exp),
		Unexamined: unexamined,
		Comment:    comment,
		Mask:       mask,
	}
	s.Block = p.parseStatementBlock()
	if p.readByte() != 0x52 {
		p.fail("如果真语句缺少结束标记 0x52")
	}
	p.readByte() // 0x73
	return s
}

func (p *parser) parseIfElseStatement(exp *CallExpression, unexamined, comment string, mask bool) Statement {
	s := &IfElseStatement{
		Condition:  firstParam(exp),
		Unexamined: unexamined,
		Comment:    comment,
		Mask:       mask,
	}
	s.BlockOnTrue = p.parseStatementBlock()
	if p.readByte() != 0x50 {
		p.fail("如果语句缺少否则标记 0x50")
	}
	s.BlockOnFalse = p.parseStatementBlock()
	if p.readByte() != 0x51 {
		p.fail("如果语句缺少结束标记 0x51")
	}
	p.readByte() // 0x72
	return s
}

// parseLoopStatement handles the 0x70 ... 0x71 loop construct. The head call
// selects the loop kind: 3=判断循环首, 5=循环判断首, 7=计次循环首,
// 9=变量循环首.
func (p *parser) parseLoopStatement(head *CallExpression, headUnexamined, headComment string, headMask bool) Statement {
	if head.LibraryID != 0 {
		p.fail("循环头部调用的支持库 ID 应为 0，得到 %d", head.LibraryID)
	}
	block := p.parseStatementBlock()
	if p.readByte() != 0x71 {
		p.fail("循环体缺少结束标记 0x71")
	}
	end, endUnexamined, endComment, endMask := p.parseCallExpression()
	commentStart, commentEnd := headComment, endComment
	maskStart, maskEnd := headMask, endMask
	switch head.MethodID {
	case 3: // 判断循环首
		return &WhileStatement{
			Condition:      firstParam(head),
			Block:          block,
			Unexamined:     headUnexamined,
			CommentOnStart: commentStart,
			CommentOnEnd:   commentEnd,
			MaskOnStart:    maskStart,
			MaskOnEnd:      maskEnd,
		}
	case 5: // 循环判断首
		return &DoWhileStatement{
			Condition:      firstParam(end),
			Block:          block,
			Unexamined:     endUnexamined,
			CommentOnStart: commentStart,
			CommentOnEnd:   commentEnd,
			MaskOnStart:    maskStart,
			MaskOnEnd:      maskEnd,
		}
	case 7: // 计次循环首
		return &CounterStatement{
			Count:          firstParam(head),
			Var:            paramAt(head, 1),
			Block:          block,
			Unexamined:     headUnexamined,
			CommentOnStart: commentStart,
			CommentOnEnd:   commentEnd,
			MaskOnStart:    maskStart,
			MaskOnEnd:      maskEnd,
		}
	case 9: // 变量循环首
		return &ForStatement{
			Start:          paramAt(head, 0),
			End:            paramAt(head, 1),
			Step:           paramAt(head, 2),
			Var:            paramAt(head, 3),
			Block:          block,
			Unexamined:     headUnexamined,
			CommentOnStart: commentStart,
			CommentOnEnd:   commentEnd,
			MaskOnStart:    maskStart,
			MaskOnEnd:      maskEnd,
		}
	default:
		p.fail("未知的循环类型（库方法 ID %d）", head.MethodID)
		return nil
	}
}

// --- expression parsing ---------------------------------------------------

// parseExpression mirrors CodeDataParser.ParseExpression. parseMember enables
// the trailing member/array access loop.
func (p *parser) parseExpression(parseMember bool) Expression {
	p.enter()
	defer p.leave()
	var result Expression
	for {
		typ := p.readByte()
		switch typ {
		case 0x01:
			result = ParamListEnd{}
		case 0x16:
			result = DefaultValueExpression{}
		case 0x17:
			result = NumberLiteral{Value: p.readF64()}
		case 0x18:
			result = BoolLiteral{Value: p.readI16() != 0}
		case 0x19:
			result = DateTimeLiteral{Value: oaDate(p.readF64())}
		case 0x1A:
			result = StringLiteral{Value: p.readBStr()}
		case 0x1B:
			result = ConstantExpression{LibraryID: -2, ConstantID: int(p.readI32())}
		case 0x1C:
			lib := int(int16(p.readI16() - 1))
			id := int(int16(p.readI16() - 1))
			result = ConstantExpression{LibraryID: lib, ConstantID: id}
		case 0x1D:
			// Prefix for a variable reference: 0x1D 0x38 <int32 varId>.
			continue
		case 0x1E:
			result = MethodPtrExpression{MethodID: int(p.readI32())}
		case 0x21:
			result = p.parseCallExpressionWithoutType()
		case 0x23:
			// 0x23 stores struct id first, library id second (see the
			// EmnuConstantExpression constructor in the reference implementation).
			structID := int(int16(p.readI16() - 1))
			lib := int(int16(p.readI16() - 1))
			memberID := int(p.readI32() - 1)
			result = EnumConstantExpression{LibraryID: lib, StructID: structID, MemberID: memberID}
		case 0x37:
			continue
		case 0x1F:
			arr := &ArrayLiteralExpression{}
			for {
				exp := p.parseExpression(true)
				if _, ok := exp.(ArrayLiteralEnd); ok {
					break
				}
				arr.Items = append(arr.Items, exp)
			}
			result = arr
		case 0x20:
			result = ArrayLiteralEnd{}
		case 0x38:
			variable := int(p.readI32())
			if variable == NaVVariableID {
				if p.readByte() != 0x3A {
					p.fail("This 表达式缺少 0x3A")
				}
				return p.parseExpression(true)
			}
			result = VariableExpression{ID: variable}
			// The reference implementation sets its `parseMember` local to
			// true here, so even a nested ParseExpression(false) (e.g. the
			// index of an array access) consumes trailing member accesses.
			parseMember = true
		case 0x3B:
			result = NumberLiteral{Value: float64(p.readI32())}
		default:
			p.fail("未知的表达式类型 0x%02X", typ)
		}
		break
	}

	if !parseMember {
		return result
	}
	if !isMemberCapable(result) {
		return result
	}
	for !p.eof() {
		op := p.readByte()
		switch op {
		case 0x39:
			memberID := int(p.readI32())
			structID := int(p.readI32())
			if isLibDataType(structID) {
				lib, typeID := decomposeLibDataTypeID(structID)
				result = &AccessMemberExpression{Target: result, LibraryID: lib, StructID: typeID, MemberID: memberID - 1}
			} else {
				result = &AccessMemberExpression{Target: result, LibraryID: -2, StructID: structID, MemberID: memberID}
			}
		case 0x3A:
			idx := p.parseExpression(false)
			result = &AccessArrayExpression{Target: result, Index: idx}
		case 0x37:
			return result
		default:
			p.pos--
			return result
		}
	}
	return result
}

// parseParamList reads expressions until ParamListEnd.
func (p *parser) parseParamList() *ParamListExpression {
	list := &ParamListExpression{}
	for {
		exp := p.parseExpression(true)
		if _, ok := exp.(ParamListEnd); ok {
			return list
		}
		list.Items = append(list.Items, exp)
	}
}

// parseCallExpressionWithoutType reads a call expression: method id, library
// id, flags, unexamined source, comment and the parameter list.
func (p *parser) parseCallExpressionWithoutType() *CallExpression {
	methodID := int(p.readI32())
	libraryID := int(p.readI16())
	flag := p.readI16()
	unexamined := trimNUL(p.readBStr())
	comment := trimNUL(p.readBStr())
	_ = unexamined
	_ = comment
	exp := &CallExpression{
		LibraryID:     libraryID,
		MethodID:      methodID,
		InvokeSpecial: flag&0x10 != 0,
	}
	if !p.eof() {
		switch p.readByte() {
		case 0x36:
			exp.ParamList = p.parseParamList()
		case 0x38:
			p.pos--
			exp.Target = p.parseExpression(true)
			exp.ParamList = p.parseParamList()
		default:
			p.pos--
			p.fail("调用表达式缺少参数表标记")
		}
	}
	return exp
}

// parseCallExpression reads a call expression and returns the statement-level
// metadata (unexamined source, comment, mask flag).
func (p *parser) parseCallExpression() (exp *CallExpression, unexamined, comment string, mask bool) {
	methodID := int(p.readI32())
	libraryID := int(p.readI16())
	flag := p.readI16()
	unexamined = trimNUL(p.readBStr())
	comment = trimNUL(p.readBStr())
	mask = flag&0x20 != 0
	exp = &CallExpression{
		LibraryID:     libraryID,
		MethodID:      methodID,
		InvokeSpecial: flag&0x10 != 0,
	}
	if !p.eof() {
		switch p.readByte() {
		case 0x36:
			exp.ParamList = p.parseParamList()
		case 0x38:
			p.pos--
			exp.Target = p.parseExpression(true)
			exp.ParamList = p.parseParamList()
		default:
			p.pos--
			p.fail("调用表达式缺少参数表标记")
		}
	}
	return exp, unexamined, comment, mask
}

func trimNUL(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			return s[:i]
		}
	}
	return s
}

// firstParam returns the first parameter of a call, or nil.
func firstParam(call *CallExpression) Expression {
	return paramAt(call, 0)
}

func paramAt(call *CallExpression, i int) Expression {
	if call == nil || call.ParamList == nil || i < 0 || i >= len(call.ParamList.Items) {
		return nil
	}
	return call.ParamList.Items[i]
}

func isMemberCapable(e Expression) bool {
	switch e.(type) {
	case VariableExpression, *CallExpression, *AccessMemberExpression, *AccessArrayExpression:
		return true
	}
	return false
}

// NaVVariableID is the placeholder variable id that introduces a This (0x38)
// expression in the byte stream.
const NaVVariableID = 0x0500FFFE

func isLibDataType(id int) bool {
	return uint32(id)&0xFF000000 == 0 && id != 0
}

func decomposeLibDataTypeID(id int) (lib, typeID int) {
	return id>>16 - 1, int(int16(id)) - 1
}

// typeOf returns the high byte of an id (its object kind).
func typeOf(id int) int { return id & -16777216 } // 0xFF000000
