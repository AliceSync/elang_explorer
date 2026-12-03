package codedata

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// Exported nodes are plain data: they keep the decoded structure usable by a
// GUI or a JSON dump, while Render produces readable code.

// DefaultValueExpression is the "default value" placeholder (0x16).
type DefaultValueExpression struct{}

// ParamListEnd and ArrayLiteralEnd are internal end markers.
type ParamListEnd struct{}
type ArrayLiteralEnd struct{}

// NumberLiteral is a numeric literal. 易语言 stores all numbers as float64.
type NumberLiteral struct{ Value float64 }

// BoolLiteral is 真/假.
type BoolLiteral struct{ Value bool }

// StringLiteral is a text literal.
type StringLiteral struct{ Value string }

// DateTimeLiteral is a date/time literal.
type DateTimeLiteral struct{ Value time.Time }

// ConstantExpression references a user (#常量) or support library constant.
type ConstantExpression struct {
	LibraryID  int
	ConstantID int
}

// EnumConstantExpression references a support library enum member.
type EnumConstantExpression struct {
	LibraryID int
	StructID  int
	MemberID  int
}

// MethodPtrExpression is a method pointer literal (&子程序).
type MethodPtrExpression struct{ MethodID int }

// VariableExpression references a variable/parameter/field.
type VariableExpression struct{ ID int }

// ArrayLiteralExpression is an array literal {a, b, c}.
type ArrayLiteralExpression struct{ Items []Expression }

// ParamListExpression holds a call's arguments.
type ParamListExpression struct{ Items []Expression }

// AccessMemberExpression is target.member or target[0x...].
type AccessMemberExpression struct {
	Target    Expression
	LibraryID int
	StructID  int
	MemberID  int
}

// AccessArrayExpression is target[index].
type AccessArrayExpression struct {
	Target Expression
	Index  Expression
}

// CallExpression is a command/method call, and also represents operators.
type CallExpression struct {
	// LibraryID: >=0 support library index, -1 empty, -2 user method, -3 DLL.
	LibraryID     int
	MethodID      int
	InvokeSpecial bool
	Target        Expression
	ParamList     *ParamListExpression
}

// OperatorInfo describes how an operator call is rendered.
type OperatorInfo struct {
	Operator   string
	Precedence int
	Kind       int // 0 unary, 1 binary, 2 multi
}

var operatorMap = map[int]OperatorInfo{
	15: {"*", 2, 2},
	16: {"/", 2, 2},
	17: {"\\", 3, 2},
	18: {"%", 4, 2},
	19: {"+", 5, 2},
	20: {"-", 5, 2},
	21: {"-", 1, 0},
	38: {"==", 6, 1},
	39: {"!=", 6, 1},
	40: {"<", 6, 1},
	41: {">", 6, 1},
	42: {"<=", 6, 1},
	43: {">=", 6, 1},
	44: {"?=", 6, 1},
	45: {"&&", 7, 2},
	46: {"||", 8, 2},
	52: {"=", 9, 1},
}

// TryOperator reports whether this call is rendered as an operator.
func (e *CallExpression) TryOperator() (OperatorInfo, bool) {
	if e == nil || e.Target != nil || e.LibraryID != 0 {
		return OperatorInfo{}, false
	}
	info, ok := operatorMap[e.MethodID]
	return info, ok
}

// --- rendering ------------------------------------------------------------

func renderExpr(w *strings.Builder, r Resolver, e Expression, lowest int) {
	if e == nil {
		return
	}
	if call, ok := e.(*CallExpression); ok {
		call.renderPrec(w, r, lowest)
		return
	}
	e.Render(w, r, lowest)
}

// formatNumber mimics C# double.ToString(): the shortest round-trippable
// representation, plain (no exponent) for ordinary magnitudes and scientific
// for very large/small values. Using Go's 'g' verb would print 1e+06 where
// 易语言/IDE prints 1000000.
func formatNumber(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0:
		if math.Signbit(v) {
			return "-0"
		}
		return "0"
	}
	abs := math.Abs(v)
	if abs >= 1e-4 && abs < 1e15 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strings.ToUpper(strconv.FormatFloat(v, 'e', -1, 64))
}

// Render implements Expression.
func (e DefaultValueExpression) Render(w *strings.Builder, r Resolver, lowest int) {}

// Render implements Expression.
func (e ParamListEnd) Render(w *strings.Builder, r Resolver, lowest int) {}

// Render implements Expression.
func (e ArrayLiteralEnd) Render(w *strings.Builder, r Resolver, lowest int) {}

// Render implements Expression.
func (e NumberLiteral) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteString(formatNumber(e.Value))
}

// Render implements Expression.
func (e BoolLiteral) Render(w *strings.Builder, r Resolver, lowest int) {
	if e.Value {
		w.WriteString("真")
	} else {
		w.WriteString("假")
	}
}

// Render implements Expression.
func (e StringLiteral) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteString("“")
	w.WriteString(e.Value)
	w.WriteString("”")
}

// Render implements Expression.
func (e DateTimeLiteral) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteByte('[')
	if !e.Value.IsZero() {
		if e.Value.Hour() == 0 && e.Value.Minute() == 0 && e.Value.Second() == 0 && e.Value.Nanosecond() == 0 {
			w.WriteString(e.Value.Format("2006年01月02日"))
		} else {
			w.WriteString(e.Value.Format("2006年01月02日15时04分05秒"))
		}
	}
	w.WriteByte(']')
}

// Render implements Expression.
func (e ConstantExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteByte('#')
	if e.LibraryID == -2 {
		w.WriteString(r.UserName(e.ConstantID))
	} else {
		w.WriteString(r.LibConstName(e.LibraryID, e.ConstantID))
	}
}

// Render implements Expression.
func (e EnumConstantExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteByte('#')
	w.WriteString(r.LibTypeName(e.LibraryID, e.StructID))
	w.WriteByte('.')
	w.WriteString(r.LibTypeMemberName(e.LibraryID, e.StructID, e.MemberID))
}

// Render implements Expression.
func (e MethodPtrExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteByte('&')
	w.WriteString(r.UserName(e.MethodID))
}

// Render implements Expression.
func (e VariableExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteString(r.UserName(e.ID))
}

// Render implements Expression.
func (e *ArrayLiteralExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteByte('{')
	for i, item := range e.Items {
		if i > 0 {
			w.WriteString(", ")
		}
		renderExpr(w, r, item, int(^uint(0)>>1))
	}
	w.WriteByte('}')
}

// Render implements Expression.
func (e *ParamListExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	w.WriteByte('(')
	for i, item := range e.Items {
		if i > 0 {
			w.WriteString(", ")
		}
		renderExpr(w, r, item, int(^uint(0)>>1))
	}
	w.WriteByte(')')
}

// Render implements Expression.
func (e *AccessArrayExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	renderExpr(w, r, e.Target, int(^uint(0)>>1))
	w.WriteByte('[')
	renderExpr(w, r, e.Index, int(^uint(0)>>1))
	w.WriteByte(']')
}

// Render implements Expression.
func (e *AccessMemberExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	if v, ok := e.Target.(VariableExpression); ok && typeOf(v.ID) == typeFormSelf {
		// Access to a window's own member: omit the implicit "窗口自身." prefix.
	} else {
		renderExpr(w, r, e.Target, int(^uint(0)>>1))
		w.WriteByte('.')
	}
	if e.LibraryID == -2 {
		if typeOf(e.StructID) == typeForm && e.MemberID&0xFF000000 == 0 {
			w.WriteString(r.LibTypeMemberName(0, 0, e.MemberID-1))
		} else {
			w.WriteString(r.UserName(e.MemberID))
		}
		return
	}
	w.WriteString(r.LibTypeMemberName(e.LibraryID, e.StructID, e.MemberID))
}

// Render implements Expression; operators ignore the precedence hint here.
func (e *CallExpression) Render(w *strings.Builder, r Resolver, lowest int) {
	e.renderPrec(w, r, lowest)
}

func (e *CallExpression) renderPrec(w *strings.Builder, r Resolver, lowest int) {
	if info, ok := e.TryOperator(); ok {
		e.renderOperator(w, r, info, lowest)
		return
	}
	if e.Target != nil {
		renderExpr(w, r, e.Target, int(^uint(0)>>1))
		w.WriteByte('.')
	}
	if e.InvokeSpecial && e.LibraryID == -2 {
		if classID := r.MethodClassID(e.MethodID); classID != 0 && typeOf(classID) == typeClass {
			w.WriteString(r.UserName(classID))
			w.WriteByte('.')
		}
	}
	if e.LibraryID == -2 || e.LibraryID == -3 {
		w.WriteString(r.UserName(e.MethodID))
	} else {
		w.WriteString(r.LibCmdName(e.LibraryID, e.MethodID))
	}
	w.WriteByte(' ')
	if e.ParamList != nil {
		e.ParamList.Render(w, r, 0)
	} else {
		w.WriteString("()")
	}
}

func (e *CallExpression) renderOperator(w *strings.Builder, r Resolver, info OperatorInfo, lowest int) {
	needBrackets := info.Precedence > lowest
	if needBrackets {
		w.WriteByte('(')
	}
	var params []Expression
	if e.ParamList != nil {
		params = e.ParamList.Items
	}
	switch info.Kind {
	case 0: // unary
		w.WriteString(info.Operator)
		if len(params) > 0 {
			renderExpr(w, r, params[0], info.Precedence)
		}
	case 1, 2: // binary / multi
		if len(params) == 0 {
			w.WriteByte(' ')
			w.WriteString(info.Operator)
			w.WriteByte(' ')
			break
		}
		renderExpr(w, r, params[0], info.Precedence)
		w.WriteByte(' ')
		w.WriteString(info.Operator)
		w.WriteByte(' ')
		if len(params) > 1 {
			renderExpr(w, r, params[1], info.Precedence-1)
			for i := 2; i < len(params); i++ {
				w.WriteByte(' ')
				w.WriteString(info.Operator)
				w.WriteByte(' ')
				renderExpr(w, r, params[i], info.Precedence-1)
			}
		}
	}
	if needBrackets {
		w.WriteByte(')')
	}
}

// ID type tags used by the renderer.
const (
	typeFormSelf = 0x06000000
	typeClass    = 0x49000000
	typeForm     = 0x52000000
)

// oaDate converts an OLE Automation date to time.Time.
func oaDate(oa float64) time.Time {
	const baseUnix = -2209161600 // 1899-12-30T00:00:00Z
	secs := oa * 86400
	return time.Unix(baseUnix+int64(secs), int64((secs-float64(int64(secs)))*1e9)).UTC()
}
