package codedata

// review_test.go is the independent acceptance suite for internal/codedata.
//
// Every expectation below is derived from the public-domain reference
// implementation in OpenEpl/EProjectFile:
//   - CodeDataParser.cs (byte layout / opcodes)
//   - Expressions/*.cs and Statements/*.cs (field semantics and ToTextCode)
// It is intentionally written by a reviewer, not by the implementation author.
//
// dns.e is only ever read as bytes: nothing from the project is executed.

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ---------------------------------------------------------------------------
// resolver used by the rendering expectations
// ---------------------------------------------------------------------------

// reviewResolver gives every id a deterministic, self-describing name so that
// a wrong id (e.g. a swapped struct/library index) changes the rendered text.
type reviewResolver struct{}

func (reviewResolver) UserName(id int) string          { return fmt.Sprintf("U%08X", uint32(id)) }
func (reviewResolver) DataTypeName(id int) string      { return fmt.Sprintf("T%08X", uint32(id)) }
func (reviewResolver) LibCmdName(lib, id int) string   { return fmt.Sprintf("C%d_%d", lib, id) }
func (reviewResolver) LibTypeName(lib, id int) string  { return fmt.Sprintf("LT%d_%d", lib, id) }
func (reviewResolver) LibConstName(lib, id int) string { return fmt.Sprintf("LC%d_%d", lib, id) }
func (reviewResolver) LibTypeMemberName(lib, typeID, memberID int) string {
	return fmt.Sprintf("LM%d_%d_%d", lib, typeID, memberID)
}
func (reviewResolver) MethodClassID(methodID int) int { return 0 }

// ---------------------------------------------------------------------------
// byte level test encoder (mirrors MethodCodeDataWriterArgs usage in C#)
// ---------------------------------------------------------------------------

type tb struct{ b []byte }

func (t *tb) u8(v byte) *tb { t.b = append(t.b, v); return t }
func (t *tb) i16(v int) *tb { t.b = append(t.b, byte(v), byte(v>>8)); return t }
func (t *tb) i32(v int) *tb {
	t.b = append(t.b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	return t
}
func (t *tb) f64(v float64) *tb {
	bits := math.Float64bits(v)
	for i := 0; i < 8; i++ {
		t.b = append(t.b, byte(bits>>(8*i)))
	}
	return t
}

// bstr encodes a BSTR as written by ExtensionMethod.WriteBStr: int32 length
// including the trailing NUL. An empty Go string is encoded as a null BSTR.
func (t *tb) bstr(s string) *tb {
	if s == "" {
		return t.i32(0)
	}
	t.i32(len(s) + 1)
	t.b = append(t.b, s...)
	return t.u8(0)
}

// callHeader mirrors the start of CodeDataParser.ParseCallExpressionWithoutType.
func reviewCallHeader(methodID, libID, flag int, unexamined, comment string) []byte {
	t := &tb{}
	t.i32(methodID).i16(libID).i16(flag).bstr(unexamined).bstr(comment)
	return t.b
}

// callWithParams is a full call expression payload: header, 0x36, params, 0x01.
func reviewCallWithParams(methodID, libID int, params ...[]byte) []byte {
	t := &tb{}
	t.b = append(t.b, reviewCallHeader(methodID, libID, 0, "", "")...)
	t.u8(0x36)
	for _, p := range params {
		t.b = append(t.b, p...)
	}
	t.u8(0x01)
	return t.b
}

// stmt prefixes a statement type byte to a call payload.
func reviewStmt(typ byte, call []byte) []byte { return append([]byte{typ}, call...) }

// stmtCall builds a statement carrying a plain call.
func reviewStmtCall(typ byte, methodID, libID, flag int, unexamined, comment string, params ...[]byte) []byte {
	t := &tb{}
	t.b = append(t.b, reviewCallHeader(methodID, libID, flag, unexamined, comment)...)
	t.u8(0x36)
	for _, p := range params {
		t.b = append(t.b, p...)
	}
	t.u8(0x01)
	return reviewStmt(typ, t.b)
}

// --- expression encoders (writer-compatible; see Expression.WriteTo) -------

func exNumber(v float64) []byte { t := &tb{}; t.u8(0x17).f64(v); return t.b }
func exInt(v int) []byte        { t := &tb{}; t.u8(0x3B).i32(v); return t.b }
func exBool(v bool) []byte {
	n := 0
	if v {
		n = -1
	}
	t := &tb{}
	t.u8(0x18).i16(n)
	return t.b
}
func exString(s string) []byte  { t := &tb{}; t.u8(0x1A).bstr(s); return t.b }
func exDate(oa float64) []byte  { t := &tb{}; t.u8(0x19).f64(oa); return t.b }
func exDefault() []byte         { return []byte{0x16} }
func exVar(id int) []byte       { t := &tb{}; t.u8(0x1D).u8(0x38).i32(id).u8(0x37); return t.b }
func exMethodPtr(id int) []byte { t := &tb{}; t.u8(0x1E).i32(id); return t.b }
func exUserConst(id int) []byte { t := &tb{}; t.u8(0x1B).i32(id); return t.b }
func exLibConst(lib, id int) []byte {
	t := &tb{}
	t.u8(0x1C).i16(lib + 1).i16(id + 1)
	return t.b
}

// exEnum writes 0x23 <struct+1> <lib+1> <member+1>: the first value is the
// struct id, the second one is the support library index (CodeDataParser.cs:397,
// EmnuConstantExpression(short structId, short libraryId, int memberId)).
func exEnum(structID, lib, member int) []byte {
	t := &tb{}
	t.u8(0x23).i16(structID + 1).i16(lib + 1).i32(member + 1)
	return t.b
}

func exArray(items ...[]byte) []byte {
	t := &tb{}
	t.u8(0x1F)
	for _, it := range items {
		t.b = append(t.b, it...)
	}
	t.u8(0x20)
	return t.b
}

// exMemberOfVar encodes a user defined member access on a variable:
// 0x1D 0x38 <varId> 0x39 <memberId> <structId> 0x37.
func exMemberOfVar(varID, memberID, structID int) []byte {
	t := &tb{}
	t.u8(0x1D).u8(0x38).i32(varID)
	t.u8(0x39).i32(memberID).i32(structID)
	t.u8(0x37)
	return t.b
}

// exLibMemberOfVar encodes a support-library member access on a variable.
// The combined 0x39 struct/librarary word is (struct+1) | (lib+1)<<16.
func exLibMemberOfVar(varID, lib, typeID, memberIndex int) []byte {
	combined := ((lib + 1) << 16) | (typeID + 1)
	t := &tb{}
	t.u8(0x1D).u8(0x38).i32(varID)
	t.u8(0x39).i32(memberIndex + 1).i32(combined)
	t.u8(0x37)
	return t.b
}

// exArrayIndex encodes an array access: 0x1D 0x38 <varId> 0x3A <index> 0x37.
func exArrayIndex(varID int, index []byte) []byte {
	t := &tb{}
	t.u8(0x1D).u8(0x38).i32(varID)
	t.u8(0x3A)
	t.b = append(t.b, index...)
	t.u8(0x37)
	return t.b
}

// exMemberIndex is an index expression that is itself a member access, as
// written by AccessArrayExpression.WriteTo for an In0x38Expression index:
// 0x38 <varId> 0x39 <memberId> <structId>  (the trailing 0x37 belongs to the
// enclosing array access).
func exMemberIndex(varID, memberID, structID int) []byte {
	t := &tb{}
	t.u8(0x38).i32(varID)
	t.u8(0x39).i32(memberID).i32(structID)
	return t.b
}

// exCall encodes a call expression used as a parameter.
func exCall(methodID, libID int, params ...[]byte) []byte {
	return append([]byte{0x21}, reviewCallWithParams(methodID, libID, params...)...)
}

// exCallOnVar encodes a ThisCall (target) expression: 0x21 header 0x38 <var>
// 0x36 params 0x01.
func exCallOnVar(varID, methodID, libID int, params ...[]byte) []byte {
	t := &tb{}
	t.u8(0x21)
	t.b = append(t.b, reviewCallHeader(methodID, libID, 0, "", "")...)
	t.u8(0x38).i32(varID).u8(0x37)
	for _, p := range params {
		t.b = append(t.b, p...)
	}
	t.u8(0x01)
	return t.b
}

// --- statement constructors ------------------------------------------------

func exStmt(s string) []byte { return reviewStmtCall(0x6A, 0, 0, 0, "", "", exString(s)) }

func ifStmt(cond []byte, block []byte) []byte {
	out := reviewStmtCall(0x6C, 1, 0, 0, "", "", cond)
	out = append(out, block...)
	return append(out, 0x52, 0x73)
}

func ifElseStmt(cond []byte, trueBlock, falseBlock []byte) []byte {
	out := reviewStmtCall(0x6B, 0, 0, 0, "", "", cond)
	out = append(out, trueBlock...)
	out = append(out, 0x50)
	out = append(out, falseBlock...)
	return append(out, 0x51, 0x72)
}

// switchStmt builds 0x6D 0x6E [case ... 0x53]* 0x6F <default> 0x54 0x74.
// head stores the encoded call header+params of each case.
func switchStmt(cases []struct {
	call  []byte
	block []byte
}, defaultBlock []byte) []byte {
	out := []byte{0x6D}
	for _, c := range cases {
		out = append(out, 0x6E)
		out = append(out, c.call...)
		out = append(out, c.block...)
		out = append(out, 0x53)
	}
	out = append(out, 0x6F)
	out = append(out, defaultBlock...)
	return append(out, 0x54, 0x74)
}

func whileStmt(cond []byte, block []byte) []byte {
	out := reviewStmtCall(0x70, 3, 0, 0, "", "", cond)
	out = append(out, block...)
	out = append(out, 0x55, 0x71)
	return append(out, reviewCallWithParams(4, 0)...)
}

func doWhileStmt(cond []byte, block []byte) []byte {
	out := reviewStmtCall(0x70, 5, 0, 0, "", "", nil...)
	out = append(out, block...)
	out = append(out, 0x55, 0x71)
	return append(out, reviewCallWithParams(6, 0, cond)...)
}

func counterStmt(count, v, block []byte) []byte {
	out := reviewStmtCall(0x70, 7, 0, 0, "", "", count, v)
	out = append(out, block...)
	out = append(out, 0x55, 0x71)
	return append(out, reviewCallWithParams(8, 0)...)
}

func forStmt(start, end, step, v, block []byte) []byte {
	out := reviewStmtCall(0x70, 9, 0, 0, "", "", start, end, step, v)
	out = append(out, block...)
	out = append(out, 0x55, 0x71)
	return append(out, reviewCallWithParams(10, 0)...)
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

const varA = 0x25000010
const varB = 0x25000011
const userMethod = 0x04010001

func reviewParseBytes(t *testing.T, data []byte) *StatementBlock {
	t.Helper()
	block, err := ParseStatementBlock(data, func(b []byte) string { return string(b) })
	if err != nil {
		t.Fatalf("ParseStatementBlock(% X...) returned error: %v", reviewTruncate(data, 40), err)
	}
	return block
}

func reviewTruncate(b []byte, n int) []byte {
	if len(b) <= n {
		return b
	}
	return b[:n]
}

func reviewRenderBlock(block *StatementBlock) string { return block.Render(reviewResolver{}, 0) }

func reviewRenderOne(t *testing.T, data []byte) string {
	t.Helper()
	return reviewRenderBlock(reviewParseBytes(t, data))
}

// ---------------------------------------------------------------------------
// statement rendering: one case per statement opcode of CodeDataParser.cs
// ---------------------------------------------------------------------------

func TestReviewStatementRendering(t *testing.T) {
	condTrue := exBool(true)
	// A plain statement call renders as  <lib command> (<params>).
	callStmt := reviewStmtCall(0x6A, 0, 0, 0, "", "", exString("x")) // 信息框 (“x”)

	cases := []struct {
		name string
		data []byte
		want string
	}{
		{
			name: "plain call statement",
			data: callStmt,
			want: "C0_0 (“x”)",
		},
		{
			name: "masked call statement with comment",
			data: reviewStmtCall(0x6A, 0, 0, 0x20, "", "说明", exString("x")),
			want: "' C0_0 (“x”)  ' 说明",
		},
		{
			name: "empty expression statement (library id -1)",
			data: reviewStmtCall(0x6A, 0, -1, 0, "", ""),
			want: "",
		},
		{
			name: "empty expression statement with comment",
			data: reviewStmtCall(0x6A, 0, -1, 0, "", "只有注释"),
			want: "' 只有注释",
		},
		{
			name: "unexamined statement keeps raw source",
			data: reviewStmtCall(0x6A, 0, 0, 0x20, "信息框 (“原样”)", ""),
			want: "' 信息框 (“原样”)",
		},
		{
			name: "if-true block",
			data: ifStmt(condTrue, exStmt("x")),
			want: ".如果真 (真)\n    C0_0 (“x”)\n.如果真结束",
		},
		{
			name: "if/else block",
			data: ifElseStmt(condTrue, exStmt("x"), exStmt("y")),
			want: ".如果 (真)\n    C0_0 (“x”)\n.否则\n    C0_0 (“y”)\n.如果结束",
		},
		{
			name: "if-true with nested while",
			data: ifStmt(condTrue, whileStmt(condTrue, exStmt("x"))),
			want: ".如果真 (真)\n    .判断循环首 (真)\n        C0_0 (“x”)\n    .判断循环尾 ()\n.如果真结束",
		},
		{
			name: "switch with two cases and default",
			data: switchStmt([]struct {
				call  []byte
				block []byte
			}{
				{reviewCallWithParams(2, 0, exNumber(1)), exStmt("a")},
				{reviewCallWithParams(2, 0, exNumber(2)), exStmt("b")},
			}, exStmt("c")),
			want: ".判断开始 (1)\n    C0_0 (“a”)\n.判断 (2)\n    C0_0 (“b”)\n.默认\n    C0_0 (“c”)\n.判断结束",
		},
		{
			name: "while (判断循环首)",
			data: whileStmt(condTrue, exStmt("x")),
			want: ".判断循环首 (真)\n    C0_0 (“x”)\n.判断循环尾 ()",
		},
		{
			name: "do-while (循环判断首)",
			data: doWhileStmt(condTrue, exStmt("x")),
			want: ".循环判断首 ()\n    C0_0 (“x”)\n.循环判断尾 (真)",
		},
		{
			name: "counter (计次循环首)",
			data: counterStmt(exNumber(5), exVar(varA), exStmt("x")),
			want: ".计次循环首 (5, U25000010)\n    C0_0 (“x”)\n.计次循环尾 ()",
		},
		{
			name: "for (变量循环首)",
			data: forStmt(exNumber(1), exNumber(10), exNumber(1), exVar(varA), exStmt("x")),
			want: ".变量循环首 (1, 10, 1, U25000010)\n    C0_0 (“x”)\n.变量循环尾 ()",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reviewRenderOne(t, tc.data); got != tc.want {
				t.Errorf("render mismatch\n got: %q\nwant: %q", got, tc.want)
			}
		})
	}
}

// TestReviewSwitchUnexamined checks the special ".判断开始" + trimmed-source
// rendering of unexamined switch cases (SwitchStatement.ToTextCode).
func TestReviewSwitchUnexamined(t *testing.T) {
	first := reviewStmtCall(0x6E, 2, 0, 0, "判断 (5)", "", nil...)
	second := reviewStmtCall(0x6E, 2, 0, 0, "判断 (6)", "", nil...)
	data := []byte{0x6D}
	data = append(data, first...)
	data = append(data, 0x53)
	data = append(data, second...)
	data = append(data, 0x53, 0x6F, 0x54, 0x74)
	// The first case becomes ".判断开始 (5)"; later cases keep ".判断 (6)".
	got := reviewRenderOne(t, data)
	if !strings.Contains(got, ".判断开始 (5)") {
		t.Errorf("first unexamined case should render as .判断开始 + source suffix, got %q", got)
	}
	if !strings.Contains(got, ".判断 (6)") {
		t.Errorf("later unexamined case should render as . + source, got %q", got)
	}
}

// ---------------------------------------------------------------------------
// expression rendering: one case per expression opcode / rendering rule
// ---------------------------------------------------------------------------

func TestReviewExpressionRendering(t *testing.T) {
	cases := []struct {
		name string
		expr []byte
		want string
	}{
		{"number", exNumber(3.5), "3.5"},
		{"number integral", exNumber(42), "42"},
		{"int literal (0x3B)", exInt(7), "7"},
		{"bool true", exBool(true), "真"},
		{"bool false", exBool(false), "假"},
		{"string", exString("你好"), "“你好”"},
		{"date only", exDate(45000), "[2023年03月15日]"},
		{"date with time", exDate(45000.5), "[2023年03月15日12时00分00秒]"},
		{"default value renders nothing", exDefault(), ""},
		{"variable", exVar(varA), "U25000010"},
		{"method pointer", exMethodPtr(userMethod), "&U04010001"},
		{"user constant (0x1B)", exUserConst(0x18000005), "#U18000005"},
		{"library constant (0x1C)", exLibConst(1, 4), "#LC1_4"},
		{"enum constant (0x23)", exEnum(5, 1, 3), "#LT1_5.LM1_5_3"},
		{"array literal", exArray(exNumber(1), exNumber(2)), "{1, 2}"},
		{"member of variable", exMemberOfVar(varA, 0x15000020, 0x49000000), "U25000010.U15000020"},
		{"library member of variable", exLibMemberOfVar(varA, 1, 5, 3), "U25000010.LM1_5_3"},
		{"array access", exArrayIndex(varA, exNumber(2)), "U25000010[2]"},
		{"binary operator +", exCall(19, 0, exNumber(1), exNumber(2)), "1 + 2"},
		{"unary operator -", exCall(21, 0, exNumber(5)), "-5"},
		{"precedence keeps brackets", exCall(15, 0, exNumber(2), exCall(19, 0, exNumber(1), exNumber(3))), "2 * (1 + 3)"},
		{"precedence omits brackets", exCall(19, 0, exNumber(1), exCall(15, 0, exNumber(2), exNumber(3))), "1 + 2 * 3"},
		{"assignment operator", exCall(52, 0, exVar(varA), exNumber(3)), "U25000010 = 3"},
		{"plain nested call", exCall(0, 0, exNumber(1)), "C0_0 (1)"},
		{"this-call on variable", exCallOnVar(varA, userMethod, -2, exNumber(7)), "U25000010.U04010001 (7)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := reviewStmtCall(0x6A, 0, 0, 0, "", "", tc.expr)
			want := "C0_0 (" + tc.want + ")"
			if got := reviewRenderOne(t, data); got != want {
				t.Errorf("render mismatch\n got: %q\nwant: %q", got, want)
			}
		})
	}
}

// TestReviewNumberFormatting is the C# double.ToString() compatibility check:
// 易语言 writes numbers as their plain shortest representation, e.g. 1000000,
// not as an exponent like Go's strconv 'g' does.
func TestReviewNumberFormatting(t *testing.T) {
	cases := []struct {
		value float64
		want  string
	}{
		{1000000, "1000000"},
		{0.5, "0.5"},
		{-12, "-12"},
		{123456789, "123456789"},
	}
	for _, tc := range cases {
		got := reviewRenderOne(t, reviewStmtCall(0x6A, 0, 0, 0, "", "", exNumber(tc.value)))
		want := "C0_0 (" + tc.want + ")"
		if got != want {
			t.Errorf("number %v: got %q, want %q", tc.value, got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// AST level checks for field order: swapped fields still render without
// panicking, so they are asserted directly.
// ---------------------------------------------------------------------------

func firstParamOf(t *testing.T, data []byte) Expression {
	t.Helper()
	block := reviewParseBytes(t, data)
	if len(block.Statements) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(block.Statements))
	}
	es, ok := block.Statements[0].(*ExpressionStatement)
	if !ok {
		t.Fatalf("expected *ExpressionStatement, got %T", block.Statements[0])
	}
	call, ok := es.Expr.(*CallExpression)
	if !ok {
		t.Fatalf("expected *CallExpression, got %T", es.Expr)
	}
	if call.ParamList == nil || len(call.ParamList.Items) != 1 {
		t.Fatalf("expected exactly one parameter, got %+v", call.ParamList)
	}
	return call.ParamList.Items[0]
}

// TestReviewUserConstantEncoding: 0x1B is the *user defined* constant form and
// must carry LibraryID == -2 (CodeDataParser.cs:382 + ConstantExpression(int
// constantId) : this(-2, constantId)).
func TestReviewUserConstantEncoding(t *testing.T) {
	expr := firstParamOf(t, reviewStmtCall(0x6A, 0, 0, 0, "", "", exUserConst(0x18000005)))
	ce, ok := expr.(ConstantExpression)
	if !ok {
		t.Fatalf("expected ConstantExpression, got %T", expr)
	}
	if ce.LibraryID != -2 {
		t.Errorf("user constant LibraryID = %d, want -2 (renders through UserName)", ce.LibraryID)
	}
	if ce.ConstantID != 0x18000005 {
		t.Errorf("user constant ConstantID = 0x%X, want 0x18000005", ce.ConstantID)
	}
}

// TestReviewLibConstantEncoding: 0x1C stores library id first, constant id
// second, both biased by one (CodeDataParser.cs:385).
func TestReviewLibConstantEncoding(t *testing.T) {
	expr := firstParamOf(t, reviewStmtCall(0x6A, 0, 0, 0, "", "", exLibConst(1, 4)))
	ce, ok := expr.(ConstantExpression)
	if !ok {
		t.Fatalf("expected ConstantExpression, got %T", expr)
	}
	if ce.LibraryID != 1 || ce.ConstantID != 4 {
		t.Errorf("library constant = (lib %d, id %d), want (1, 4)", ce.LibraryID, ce.ConstantID)
	}
}

// TestReviewEnumConstantEncoding: 0x23 stores struct id first, library id
// second, member third (CodeDataParser.cs:397 +
// EmnuConstantExpression(short structId, short libraryId, int memberId)).
func TestReviewEnumConstantEncoding(t *testing.T) {
	expr := firstParamOf(t, reviewStmtCall(0x6A, 0, 0, 0, "", "", exEnum(5, 1, 3)))
	ee, ok := expr.(EnumConstantExpression)
	if !ok {
		t.Fatalf("expected EnumConstantExpression, got %T", expr)
	}
	if ee.StructID != 5 {
		t.Errorf("enum StructID = %d, want 5 (first id16 of 0x23)", ee.StructID)
	}
	if ee.LibraryID != 1 {
		t.Errorf("enum LibraryID = %d, want 1 (second id16 of 0x23)", ee.LibraryID)
	}
	if ee.MemberID != 3 {
		t.Errorf("enum MemberID = %d, want 3", ee.MemberID)
	}
}

// TestReviewArrayMemberIndex checks that an array index which is itself a
// member access is parsed as the index, not as a member of the array access.
// CodeDataParser.cs:415-427 sets parseMember = true in the 0x38 branch, which
// makes the nested ParseExpression(reader, encoding, false) consume 0x39.
func TestReviewArrayMemberIndex(t *testing.T) {
	expr := firstParamOf(t, reviewStmtCall(0x6A, 0, 0, 0, "", "", exArrayIndex(varA, exMemberIndex(varB, 0x15000020, 0x49000000))))
	aa, ok := expr.(*AccessArrayExpression)
	if !ok {
		t.Fatalf("expected *AccessArrayExpression, got %T (member access attached to the array instead of its index)", expr)
	}
	if _, ok := aa.Index.(*AccessMemberExpression); !ok {
		t.Fatalf("index should be *AccessMemberExpression, got %T", aa.Index)
	}
	if got, want := reviewRenderOne(t, reviewStmtCall(0x6A, 0, 0, 0, "", "", exArrayIndex(varA, exMemberIndex(varB, 0x15000020, 0x49000000)))), "C0_0 (U25000010[U25000011.U15000020])"; got != want {
		t.Errorf("array member index render mismatch\n got: %q\nwant: %q", got, want)
	}
}

// ---------------------------------------------------------------------------
// malformed / truncated input must return errors, never panic
// ---------------------------------------------------------------------------

func TestReviewMalformedInput(t *testing.T) {
	valid := ifStmt(exBool(true), whileStmt(exBool(true), exStmt("x")))

	t.Run("unknown expression opcode", func(t *testing.T) {
		data := reviewStmtCall(0x6A, 0, 0, 0, "", "", []byte{0x55})
		if _, err := ParseStatementBlock(data, nil); err == nil {
			t.Fatal("expected an error for an unknown expression opcode")
		}
	})
	t.Run("truncated statement", func(t *testing.T) {
		if _, err := ParseStatementBlock(valid[:len(valid)-1], nil); err == nil {
			t.Fatal("expected an error for truncated code data")
		}
	})
	t.Run("no panic on every prefix", func(t *testing.T) {
		for i := 0; i <= len(valid); i++ {
			func() {
				defer func() {
					if v := recover(); v != nil {
						t.Fatalf("panic on prefix length %d: %v", i, v)
					}
				}()
				_, _ = ParseStatementBlock(valid[:i], nil)
			}()
		}
	})
	t.Run("no panic on garbage", func(t *testing.T) {
		inputs := [][]byte{
			{},
			{0x00},
			{0xFF, 0xFF, 0xFF, 0xFF},
			{0x6A},
			{0x6A, 0x00},
			{0x6D, 0x6D, 0x6D},
			{0x70, 0x71, 0x01},
			{0x1F, 0x1F, 0x20},
		}
		for _, in := range inputs {
			func() {
				defer func() {
					if v := recover(); v != nil {
						t.Fatalf("panic on input % X: %v", in, v)
					}
				}()
				_, _ = ParseStatementBlock(in, nil)
			}()
		}
	})
}

// ---------------------------------------------------------------------------
// dns.e: independent extraction of every method's ExpressionData
// ---------------------------------------------------------------------------

const (
	dnsPath       = "../../testdata/dns.e"
	codeSectionID = 0x03007319
	endSectionID  = 0x07007319
)

type dnsMethodInfo struct {
	id   int
	name string
	expr []byte
}

// secReader is a minimal little-endian reader over the 程序段 payload. It is
// deliberately independent of internal/epl: it is the reviewer's own oracle
// for the container layout described by ProjectFileReader.cs and CodeSection.cs.
type secReader struct {
	data []byte
	pos  int
	err  error
}

func (r *secReader) fail(format string, args ...any) {
	if r.err == nil {
		r.err = fmt.Errorf(format, args...)
	}
}

func (r *secReader) need(n int) []byte {
	if r.err != nil {
		return make([]byte, n)
	}
	if n < 0 || r.pos+n > len(r.data) || r.pos+n < r.pos {
		r.fail("need %d bytes at %d, have %d", n, r.pos, len(r.data)-r.pos)
		return make([]byte, n)
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b
}

func (r *secReader) u8() byte {
	if r.err != nil {
		return 0
	}
	return r.need(1)[0]
}

func (r *secReader) i16() int {
	b := r.need(2)
	return int(int16(binary.LittleEndian.Uint16(b)))
}

func (r *secReader) i32() int {
	b := r.need(4)
	return int(int32(binary.LittleEndian.Uint32(b)))
}

func (r *secReader) bytes(n int) []byte { return r.need(n) }

func (r *secReader) bytesWithPrefix() []byte {
	n := r.i32()
	if r.err != nil {
		return nil
	}
	if n < 0 {
		r.fail("negative byte length %d", n)
		return nil
	}
	return r.need(n)
}

func (r *secReader) stringWithPrefix() string { return string(r.bytesWithPrefix()) }

func (r *secReader) mfcCount() int {
	if r.err != nil {
		return 0
	}
	n := int(binary.LittleEndian.Uint16(r.need(2)))
	if n != 0xFFFF {
		return n
	}
	return r.i32()
}

func (r *secReader) skipByteSized(n int) { r.need(n) }

func (r *secReader) int32sWithByteSizePrefix() []int {
	n := r.i32()
	if r.err != nil {
		return nil
	}
	if n < 0 || n%4 != 0 {
		r.fail("bad int32 array size %d", n)
		return nil
	}
	out := make([]int, n/4)
	for i := range out {
		out[i] = r.i32()
	}
	return out
}

func (r *secReader) int16sWithByteSizePrefix() []int {
	n := r.i32()
	if r.err != nil {
		return nil
	}
	if n < 0 || n%2 != 0 {
		r.fail("bad int16 array size %d", n)
		return nil
	}
	out := make([]int, n/2)
	for i := range out {
		out[i] = r.i16()
	}
	return out
}

// skipVariables skips one "blocks with id and offset" variable array.
func (r *secReader) skipVariables() {
	count := r.i32()
	size := r.i32()
	if r.err != nil {
		return
	}
	if count < 0 || size < 0 {
		r.fail("bad variable array count=%d size=%d", count, size)
		return
	}
	r.skipByteSized(size)
}

// blocksWithIDAndMemoryAddress parses the uncompressed array used by classes,
// methods, structs and DLL declarations: headerSize, ids, addresses, payloads.
func (r *secReader) blocksWithIDAndMemoryAddress(parse func(id int)) {
	headerSize := r.i32()
	if r.err != nil {
		return
	}
	if headerSize < 0 || headerSize%8 != 0 {
		r.fail("bad block header size %d", headerSize)
		return
	}
	count := headerSize / 8
	ids := make([]int, count)
	for i := range ids {
		ids[i] = r.i32()
	}
	for i := 0; i < count; i++ {
		r.i32() // memory address
	}
	for i := 0; i < count; i++ {
		parse(ids[i])
	}
}

// extractDNSMethods returns the ExpressionData of every 子程序 in dns.e, read
// independently from the C#/Go project parsers.
func extractDNSMethods(t *testing.T) []dnsMethodInfo {
	t.Helper()
	data, err := os.ReadFile(dnsPath)
	if err != nil {
		t.Fatalf("read %s: %v", dnsPath, err)
	}
	if len(data) < 8 || string(data[:8]) != "CNWTEPRG" {
		t.Fatalf("%s: bad magic", dnsPath)
	}
	pos := 8
	var code []byte
	for pos+100 <= len(data) {
		header := data[pos : pos+100]
		if binary.LittleEndian.Uint32(header[0:4]) != 0x15117319 {
			t.Fatalf("section header magic mismatch at %d", pos)
		}
		key := binary.LittleEndian.Uint32(header[8:12])
		length := int(int32(binary.LittleEndian.Uint32(header[56:60])))
		if length < 0 || pos+100+length > len(data) {
			t.Fatalf("section 0x%X length %d out of range", key, length)
		}
		payload := data[pos+100 : pos+100+length]
		if key == codeSectionID {
			code = payload
		}
		pos += 100 + length
		if key == endSectionID {
			break
		}
	}
	if code == nil {
		t.Fatalf("%s: 程序段 not found", dnsPath)
	}

	r := &secReader{data: code}
	r.i32()                      // AllocatedIdNum
	r.i32()                      // unknown, always 1 per CodeSection.cs
	r.int32sWithByteSizePrefix() // minRequiredCmds
	r.int16sWithByteSizePrefix() // minRequiredDataTypes
	r.int16sWithByteSizePrefix() // minRequiredConstants
	nlibs := r.mfcCount()
	for i := 0; i < nlibs; i++ {
		r.stringWithPrefix()
	}
	flag := r.i32()
	r.i32() // MainMethod
	if flag&1 != 0 {
		r.bytes(16) // UnknownBeforeIconData
	}
	r.bytesWithPrefix()  // IconData
	r.stringWithPrefix() // DebugCommandParameters

	// Classes (ClassInfo.ReadClasses) are needed only to reach Methods.
	r.blocksWithIDAndMemoryAddress(func(id int) {
		r.i32() // Form
		r.i32() // BaseClass
		r.stringWithPrefix()
		r.stringWithPrefix()
		methodsBytes := r.i32()
		if r.err == nil && methodsBytes < 0 {
			r.fail("negative class method id array size %d", methodsBytes)
		}
		r.skipByteSized(methodsBytes)
		r.skipVariables()
	})

	var methods []dnsMethodInfo
	r.blocksWithIDAndMemoryAddress(func(id int) {
		r.i32() // Class
		r.i32() // Flags
		r.i32() // ReturnDataType
		name := r.stringWithPrefix()
		r.stringWithPrefix() // Comment
		r.skipVariables()    // Variables
		r.skipVariables()    // Parameters
		var codeData [6][]byte
		for i := range codeData {
			codeData[i] = r.bytesWithPrefix()
		}
		methods = append(methods, dnsMethodInfo{id: id, name: decodeGBK([]byte(name)), expr: codeData[5]})
	})
	if r.err != nil {
		t.Fatalf("independent dns.e 程序段 extraction failed: %v", r.err)
	}
	return methods
}

func decodeGBK(b []byte) string {
	out, err := simplifiedchinese.GBK.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(out)
}

// TestReviewDNSMethods parses the ExpressionData of every 子程序 in dns.e with
// the shipping parser. dns.e contains 1779 subprograms: 7 with real code and
// 1772 with an empty (19 byte) body. Counting them independently also proves
// that the checker extraction is complete.
func TestReviewDNSMethods(t *testing.T) {
	methods := extractDNSMethods(t)
	if len(methods) != 1779 {
		t.Fatalf("dns.e: extracted %d subprograms, want 1779 (reference count from C# layout)", len(methods))
	}
	if len(methods) > 0 && methods[0].name != "__启动窗口_创建完毕" {
		t.Errorf("first subprogram name = %q, want %q", methods[0].name, "__启动窗口_创建完毕")
	}

	var nonEmpty, totalStatements, rendered int
	for _, m := range methods {
		block, err := ParseStatementBlock(m.expr, decodeGBK)
		if err != nil {
			t.Errorf("subprogram %q (id 0x%X, expression data %d bytes): %v", m.name, m.id, len(m.expr), err)
			continue
		}
		totalStatements += len(block.Statements)
		if len(m.expr) == 19 {
			// Empty body: exactly one empty ExpressionStatement, renders as "".
			if len(block.Statements) != 1 {
				t.Errorf("empty subprogram %q: got %d statements, want 1", m.name, len(block.Statements))
			}
			continue
		}
		nonEmpty++
		if got := block.Render(reviewResolver{}, 0); got != "" {
			rendered++
		}
	}
	if nonEmpty != 7 {
		t.Errorf("dns.e: %d subprograms with non-empty expression data, want 7", nonEmpty)
	}
	if rendered != nonEmpty {
		t.Errorf("dns.e: only %d/%d non-empty subprograms rendered non-empty code", rendered, nonEmpty)
	}
	if totalStatements < nonEmpty {
		t.Errorf("dns.e: only %d statements parsed in total", totalStatements)
	}
}

// TestReviewDNSRenderedStatements compares the exact rendered text of all 7
// non-empty dns.e subprograms against expectations generated by an independent
// Python reference renderer (/tmp/ref_render.py, a line by line port of the
// C# ToTextCode implementations). Exact equality also proves that no 判断 /
// 循环 constructs are invented for the real bodies.
func TestReviewDNSRenderedStatements(t *testing.T) {
	methods := extractDNSMethods(t)
	want := map[string]string{
		"__启动窗口_创建完毕": `C2_4 (U04010703 ())
U16010004.LM1_2_8 = “开始初始化...”
.如果真 (U04010013 () == 0)
    U16010004.LM1_2_8 = “初始化完毕！” + U05010025 + U05010026 + U05010027 + U05010028
.如果真结束
`,
		"_百度dns_左键单击": `' 运行 (“netsh interface ip set address ” ＋ #引号 ＋ “本地连接” ＋ #引号 ＋ “ dhcp”, 真, 1)
' 运行 (“netsh interface ip set dns ” ＋ #引号 ＋ “本地连接” ＋ #引号 ＋ “ dhcp”, 真, 1)
C0_176 (“netsh interface ip set dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ static ” + “180.76.76.76”, 真, 1)
C0_176 (“netsh interface ip add dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ ” + “114.114.114.114”, 真, 1)`,
		"_dns114_左键单击": `' 运行 (“netsh interface ip set address ” ＋ #引号 ＋ “本地连接” ＋ #引号 ＋ “ dhcp”, 真, 1)
C0_176 (“netsh interface ip set dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ static ” + “114.114.114.114”, 真, 1)
C0_176 (“netsh interface ip add dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ ” + “114.114.115.115”, 真, 1)`,
		"_谷歌dns_左键单击": `C0_176 (“netsh interface ip set dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ static ” + “8.8.8.8”, 真, 1)
C0_176 (“netsh interface ip add dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ ” + “8.8.4.4”, 真, 1)`,
		"_阿里dns_左键单击": `C0_176 (“netsh interface ip set dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ static ” + “223.5.5.5”, 真, 1)
C0_176 (“netsh interface ip add dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ ” + “223.6.6.6”, 真, 1)`,
		"ping": `.如果真 (C0_435 (“180.76.76.76”, 1000) == -1)
    U16010007.LM1_1_15 = 真
    U05010025 = “无法与百度dns通信”
.如果真结束
.如果真 (C0_435 (“114.114.114.114”, 1000) == -1)
    U1601000C.LM1_1_15 = 真
    U05010026 = “无法与114dns通信”
.如果真结束
.如果真 (C0_435 (“8.8.8.8”, 1000) == -1)
    U16010009.LM1_1_15 = 真
    U05010027 = “无法与谷歌dns通信”
.如果真结束
.如果真 (C0_435 (“223.5.5.5”, 1000) == -1)
    U16010008.LM1_1_15 = 真
    U05010028 = “无法与阿里dns通信”
.如果真结束
C0_13 (0)`,
		"_修改_左键单击": `U16010006.LM1_1_15 = 真
.如果真 (C0_435 (U16010005.LM1_13_8, 1000) == -1)
    C0_192 (“dns测试通信失败！禁止修改”, 0, “dns测试通信失败！禁止修改”, )
    C0_13 ()
.如果真结束
C0_176 (“netsh interface ip set dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ static ” + U16010005.LM1_13_8, 真, 1)
C0_176 (“netsh interface ip add dns ” + #LC0_0 + “本地连接” + #LC0_0 + “ ” + U16010003.LM1_13_8, 真, 1)
U16010006.LM1_1_15 = 假`,
	}
	matched := 0
	for _, m := range methods {
		if len(m.expr) == 19 {
			continue
		}
		block, err := ParseStatementBlock(m.expr, decodeGBK)
		if err != nil {
			t.Fatalf("subprogram %q: %v", m.name, err)
		}
		expected, ok := want[m.name]
		if !ok {
			t.Fatalf("no reference expectation for subprogram %q", m.name)
		}
		matched++
		if got := block.Render(reviewResolver{}, 0); got != expected {
			t.Errorf("subprogram %q render mismatch\n got: %q\nwant: %q", m.name, got, expected)
		}
	}
	if matched != len(want) || matched != 7 {
		t.Errorf("compared %d subprograms against %d reference renderings, want 7", matched, len(want))
	}
}

// ---------------------------------------------------------------------------
// dns.e AST inventory: field level comparison against the Python reference
// ---------------------------------------------------------------------------

type reviewInventory struct {
	types  map[string]int
	consts map[[2]int]int
	enums  map[[3]int]int
	ops    map[int]int
}

func newReviewInventory() *reviewInventory {
	return &reviewInventory{
		types:  map[string]int{},
		consts: map[[2]int]int{},
		enums:  map[[3]int]int{},
		ops:    map[int]int{},
	}
}

func (inv *reviewInventory) expr(e Expression) {
	switch v := e.(type) {
	case nil:
		return
	case DefaultValueExpression:
		inv.types["default"]++
	case NumberLiteral:
		inv.types["num"]++
	case BoolLiteral:
		inv.types["bool"]++
	case StringLiteral:
		inv.types["str"]++
	case DateTimeLiteral:
		inv.types["date"]++
	case ConstantExpression:
		inv.types["const"]++
		inv.consts[[2]int{v.LibraryID, v.ConstantID}]++
	case EnumConstantExpression:
		inv.types["enum"]++
		inv.enums[[3]int{v.StructID, v.LibraryID, v.MemberID}]++
	case MethodPtrExpression:
		inv.types["methodptr"]++
	case VariableExpression:
		inv.types["var"]++
	case *ArrayLiteralExpression:
		inv.types["arraylit"]++
		for _, item := range v.Items {
			inv.expr(item)
		}
	case *AccessMemberExpression:
		inv.types["member"]++
		inv.expr(v.Target)
	case *AccessArrayExpression:
		inv.types["array"]++
		inv.expr(v.Target)
		inv.expr(v.Index)
	case *CallExpression:
		inv.types["call"]++
		if _, ok := v.TryOperator(); ok {
			inv.ops[v.MethodID]++
		}
		inv.expr(v.Target)
		if v.ParamList != nil {
			for _, item := range v.ParamList.Items {
				inv.expr(item)
			}
		}
	case ParamListEnd, ArrayLiteralEnd:
		// internal markers are never part of a returned tree
	default:
		inv.types[fmt.Sprintf("%T", e)]++
	}
}

func (inv *reviewInventory) block(b *StatementBlock) {
	if b == nil {
		return
	}
	for _, s := range b.Statements {
		switch v := s.(type) {
		case *ExpressionStatement:
			inv.expr(v.Expr)
		case *UnexaminedStatement:
			// raw source, no expression tree
		case *IfStatement:
			inv.expr(v.Condition)
			inv.block(v.Block)
		case *IfElseStatement:
			inv.expr(v.Condition)
			inv.block(v.BlockOnTrue)
			inv.block(v.BlockOnFalse)
		case *SwitchStatement:
			for i := range v.Cases {
				inv.expr(v.Cases[i].Condition)
				inv.block(v.Cases[i].Block)
			}
			inv.block(v.DefaultBlock)
		case *WhileStatement:
			inv.expr(v.Condition)
			inv.block(v.Block)
		case *DoWhileStatement:
			inv.expr(v.Condition)
			inv.block(v.Block)
		case *CounterStatement:
			inv.expr(v.Count)
			inv.expr(v.Var)
			inv.block(v.Block)
		case *ForStatement:
			inv.expr(v.Start)
			inv.expr(v.End)
			inv.expr(v.Step)
			inv.expr(v.Var)
			inv.block(v.Block)
		}
	}
}

// TestReviewDNSASTInventory compares concrete node counts and id fields of
// dns.e with the independent Python reference port:
//
//	types  {"call":50,...}  (the Python port counts 56 calls; 6 are the discarded
//	        如果真 control calls, which are not expression nodes in the C# AST)
//	consts {(0,0):20}
//	ops    {19:11, 38:6, 52:12}
func TestReviewDNSASTInventory(t *testing.T) {
	methods := extractDNSMethods(t)
	inv := newReviewInventory()
	for _, m := range methods {
		if len(m.expr) == 19 {
			continue
		}
		block, err := ParseStatementBlock(m.expr, decodeGBK)
		if err != nil {
			t.Fatalf("subprogram %q: %v", m.name, err)
		}
		inv.block(block)
	}

	// The reference port counts 56 "call" bytes, but 6 of them are the
	// discarded 如果真 control calls; C# only keeps the condition parameter, so
	// the expected number of call expression nodes is 50.
	wantTypes := map[string]int{
		"call": 50, "member": 11, "var": 19, "str": 50,
		"num": 23, "const": 20, "bool": 16, "default": 2,
	}
	for typ, want := range wantTypes {
		if got := inv.types[typ]; got != want {
			t.Errorf("dns.e node type %q: %d occurrences, want %d", typ, got, want)
		}
	}
	for typ, got := range inv.types {
		if _, ok := wantTypes[typ]; !ok {
			t.Errorf("dns.e has unexpected node type %q (%d occurrences)", typ, got)
		}
	}
	if got, want := inv.consts[[2]int{0, 0}], 20; got != want {
		t.Errorf("library constant (lib=0,const=0): %d occurrences, want %d (0x1C order is library then constant)", got, want)
	}
	for pair, got := range inv.consts {
		if pair != [2]int{0, 0} {
			t.Errorf("unexpected constant pair (lib=%d,const=%d) x%d", pair[0], pair[1], got)
		}
	}
	if len(inv.enums) != 0 {
		t.Errorf("dns.e unexpectedly has enum constants: %v", inv.enums)
	}
	wantOps := map[int]int{19: 11, 38: 6, 52: 12}
	for mid, want := range wantOps {
		if got := inv.ops[mid]; got != want {
			t.Errorf("operator method %d: %d occurrences, want %d", mid, got, want)
		}
	}
	for mid, got := range inv.ops {
		if _, ok := wantOps[mid]; !ok {
			t.Errorf("unexpected operator method %d (%d occurrences)", mid, got)
		}
	}
}

// ---------------------------------------------------------------------------
// remaining rendering rules of Expressions/*.cs and Statements/*.cs
// ---------------------------------------------------------------------------

func TestReviewAdditionalRendering(t *testing.T) {
	render := func(expr []byte) string {
		return reviewRenderOne(t, reviewStmtCall(0x6A, 0, 0, 0, "", "", expr))
	}
	cases := []struct {
		name string
		expr []byte
		want string
	}{
		{
			// AccessMemberExpression.ToTextCode omits the target when it is a
			// 窗口自身 (Type_FormSelf) variable, and renders form properties
			// through LibTypeMemberName(0, 0, MemberId-1).
			name: "form self member",
			expr: exMemberOfVar(0x06000001, 3, 0x52000000),
			want: "C0_0 (LM0_0_2)",
		},
		{
			// Precedence: a lower precedence child of unary - needs brackets.
			name: "unary operator brackets",
			expr: exCall(21, 0, exCall(19, 0, exNumber(1), exNumber(2))),
			want: "C0_0 (-(1 + 2))",
		},
		{
			// Multi operand operators chain without brackets for same precedence.
			name: "three operand addition",
			expr: exCall(19, 0, exNumber(1), exNumber(2), exNumber(3)),
			want: "C0_0 (1 + 2 + 3)",
		},
		{
			// Missing operands keep the (incomplete) operator text, exactly like
			// CallExpression.ToTextCodeForOperator.
			name: "operator without operands",
			expr: exCall(19, 0),
			want: "C0_0 ( + )",
		},
		{
			name: "date epoch",
			expr: exDate(0),
			want: "C0_0 ([1899年12月30日])",
		},
		{
			name: "negative date with time",
			expr: exDate(-1.25),
			want: "C0_0 ([1899年12月28日18时00分00秒])",
		},
		{
			// DateTimeLiteral.ToTextCode checks TimeOfDay.TotalSeconds == 0, so
			// a fraction of a second must switch to the time format.
			name: "date with sub-second fraction",
			expr: exDate(45000 + 0.5/86400),
			want: "C0_0 ([2023年03月15日00时00分00秒])",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := render(tc.expr); got != tc.want {
				t.Errorf("render mismatch\n got: %q\nwant: %q", got, tc.want)
			}
		})
	}
}

// exCallOnVarInvokeSpecial encodes a ThisCall with the "invoke special"
// flag (0x10) set.
func exCallOnVarInvokeSpecial(varID, methodID, libID int, params ...[]byte) []byte {
	t := &tb{}
	t.u8(0x21)
	t.b = append(t.b, reviewCallHeader(methodID, libID, 0x10, "", "")...)
	t.u8(0x38).i32(varID).u8(0x37)
	for _, p := range params {
		t.b = append(t.b, p...)
	}
	t.u8(0x01)
	return t.b
}

// TestReviewInvokeSpecialClassPrefix covers CallExpression.ToTextCode: when
// InvokeSpecial is set on a user method call and the method has an owning
// class, the class name is prefixed before the method name.
func TestReviewInvokeSpecialClassPrefix(t *testing.T) {
	resolver := reviewResolverWithClass{reviewResolver{}}
	tok := &tb{}
	tok.u8(0x6A)
	tok.b = append(tok.b, reviewCallHeader(userMethod, -2, 0x10, "", "")...)
	tok.u8(0x38).i32(varA).u8(0x37)
	tok.b = append(tok.b, exNumber(7)...)
	tok.u8(0x01)
	data := tok.b
	block, err := ParseStatementBlock(data, nil)
	if err != nil {
		t.Fatalf("ParseStatementBlock: %v", err)
	}
	want := "U25000010.U49000007.U04010001 (7)"
	if got := block.Render(resolver, 0); got != want {
		t.Errorf("render mismatch\n got: %q\nwant: %q", got, want)
	}
}

type reviewResolverWithClass struct{ reviewResolver }

func (reviewResolverWithClass) MethodClassID(methodID int) int {
	if methodID == userMethod {
		return 0x49000007
	}
	return 0
}

// TestReviewMaskAndCommentsOnBlocks covers the mask prefix and comment suffix
// of IfStatement / WhileStatement.ToTextCode.
func TestReviewMaskAndCommentsOnBlocks(t *testing.T) {
	t.Run("if true mask and comment", func(t *testing.T) {
		tok := &tb{}
		tok.b = append(tok.b, reviewCallHeader(1, 0, 0x20, "", "条件注释")...)
		tok.u8(0x36)
		tok.b = append(tok.b, exBool(true)...)
		tok.u8(0x01)
		data := append([]byte{0x6C}, tok.b...)
		data = append(data, exStmt("x")...)
		data = append(data, 0x52, 0x73)
		want := "' .如果真 (真)  ' 条件注释\n    C0_0 (“x”)\n' .如果真结束"
		if got := reviewRenderOne(t, data); got != want {
			t.Errorf("render mismatch\n got: %q\nwant: %q", got, want)
		}
	})
	t.Run("while start and end comments", func(t *testing.T) {
		head := &tb{}
		head.b = append(head.b, reviewCallHeader(3, 0, 0x20, "", "头注释")...)
		head.u8(0x36)
		head.b = append(head.b, exBool(true)...)
		head.u8(0x01)
		data := append([]byte{0x70}, head.b...)
		data = append(data, exStmt("x")...)
		data = append(data, 0x55, 0x71)
		end := &tb{}
		end.b = append(end.b, reviewCallHeader(4, 0, 0x20, "", "尾注释")...)
		end.u8(0x36)
		end.u8(0x01)
		data = append(data, end.b...)
		want := "' .判断循环首 (真)  ' 头注释\n    C0_0 (“x”)\n' .判断循环尾 ()  ' 尾注释"
		if got := reviewRenderOne(t, data); got != want {
			t.Errorf("render mismatch\n got: %q\nwant: %q", got, want)
		}
	})
}

// TestReviewSwitchMaskQuirk covers SwitchStatement.ToTextCode using Case[0].Mask
// for the .默认 and .判断结束 lines.
func TestReviewSwitchMaskQuirk(t *testing.T) {
	first := &tb{}
	first.b = append(first.b, reviewCallHeader(2, 0, 0x20, "", "")...)
	first.u8(0x36)
	first.b = append(first.b, exNumber(1)...)
	first.u8(0x01)
	second := &tb{}
	second.b = append(second.b, reviewCallHeader(2, 0, 0, "", "")...)
	second.u8(0x36)
	second.b = append(second.b, exNumber(2)...)
	second.u8(0x01)
	data := []byte{0x6D}
	data = append(data, 0x6E)
	data = append(data, first.b...)
	data = append(data, exStmt("a")...)
	data = append(data, 0x53)
	data = append(data, 0x6E)
	data = append(data, second.b...)
	data = append(data, exStmt("b")...)
	data = append(data, 0x53)
	data = append(data, 0x6F)
	data = append(data, exStmt("c")...)
	data = append(data, 0x54, 0x74)
	want := "' .判断开始 (1)\n    C0_0 (“a”)\n.判断 (2)\n    C0_0 (“b”)\n' .默认\n    C0_0 (“c”)\n' .判断结束"
	if got := reviewRenderOne(t, data); got != want {
		t.Errorf("render mismatch\n got: %q\nwant: %q", got, want)
	}
}
