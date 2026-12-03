package codedata

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

// testResolver gives deterministic names so rendered code is easy to assert.
type testResolver struct{}

func (testResolver) UserName(id int) string          { return "v" + itoa(id) }
func (testResolver) DataTypeName(id int) string      { return "t" + itoa(id) }
func (testResolver) LibCmdName(lib, id int) string   { return "cmd" + itoa(lib) + "_" + itoa(id) }
func (testResolver) LibTypeName(lib, id int) string  { return "type" + itoa(id) }
func (testResolver) LibConstName(lib, id int) string { return "const" + itoa(id) }
func (testResolver) LibTypeMemberName(lib, t, m int) string {
	return "member" + itoa(m)
}
func (testResolver) MethodClassID(id int) int { return 0 }

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// builder assembles a method body byte stream the way the IDE writes it.
type builder struct{ bytes.Buffer }

func (b *builder) u8(v byte)    { b.WriteByte(v) }
func (b *builder) i16(v int16)  { b.WriteByte(byte(v)); b.WriteByte(byte(uint16(v) >> 8)) }
func (b *builder) i32(v int32)  { b.u16(uint16(v)); b.u16(uint16(uint32(v) >> 16)) }
func (b *builder) u16(v uint16) { b.WriteByte(byte(v)); b.WriteByte(byte(v >> 8)) }
func (b *builder) f64(v float64) {
	bits := math.Float64bits(v)
	for i := 0; i < 8; i++ {
		b.WriteByte(byte(bits >> (8 * i)))
	}
}

// bstr writes a BSTR (length includes the trailing NUL).
func (b *builder) bstr(s string) {
	if s == "" {
		b.i32(0)
		return
	}
	b.i32(int32(len(s) + 1))
	b.WriteString(s)
	b.u8(0)
}

// callPrefix writes a call header with empty unexamined/comments/flag.
func (b *builder) callPrefix(methodID int32, libID int16) {
	b.i32(methodID)
	b.i16(libID)
	b.i16(0)
	b.bstr("")
	b.bstr("")
}

func renderTestBlock(t *testing.T, data []byte) string {
	t.Helper()
	block, err := ParseStatementBlock(data, func(b []byte) string { return string(b) })
	if err != nil {
		t.Fatalf("ParseStatementBlock: %v", err)
	}
	return block.Render(testResolver{}, 0)
}

func TestParseEmptyCallStatement(t *testing.T) {
	var b builder
	b.u8(0x6A)          // 常规调用语句
	b.callPrefix(0, -1) // 空表达式调用
	b.u8(0x36)          // 参数表
	b.u8(0x01)          // 参数表结束
	got := renderTestBlock(t, b.Bytes())
	if got != "" {
		t.Errorf("渲染 = %q, 期望空串", got)
	}
}

func TestParseCallWithNumberArgument(t *testing.T) {
	var b builder
	b.u8(0x6A)
	b.callPrefix(123, -2) // 用户子程序
	b.u8(0x36)
	b.u8(0x17) // double 字面量
	b.f64(42)
	b.u8(0x01)
	got := renderTestBlock(t, b.Bytes())
	if got != "v123 (42)" {
		t.Errorf("渲染 = %q, 期望 %q", got, "v123 (42)")
	}
}

func TestParseIfElse(t *testing.T) {
	var b builder
	b.u8(0x6B) // 如果
	b.callPrefix(0, 0)
	b.u8(0x36)
	b.u8(0x18) // 逻辑字面量
	b.i16(-1)  // 真
	b.u8(0x01)
	// 真分支：一个调用语句
	b.u8(0x6A)
	b.callPrefix(7, -2)
	b.u8(0x36)
	b.u8(0x01)
	b.u8(0x50) // 否则
	b.u8(0x51) // 如果结束
	b.u8(0x72) // 尾部标记
	got := renderTestBlock(t, b.Bytes())
	want := ".如果 (真)\n    v7 ()\n.否则\n\n.如果结束"
	if got != want {
		t.Errorf("渲染 =\n%s\n期望\n%s", got, want)
	}
}

func TestParseCounterLoop(t *testing.T) {
	var b builder
	b.u8(0x70) // 循环开始
	b.callPrefix(7, 0)
	b.u8(0x36)
	b.u8(0x17)
	b.f64(3)
	b.u8(0x1D) // 变量引用前缀
	b.u8(0x38)
	b.i32(0x25000001) // 局部变量 id
	b.u8(0x01)
	b.u8(0x55) // 循环体结束标记
	b.u8(0x71) // 循环结束语句
	b.callPrefix(8, 0)
	b.u8(0x36)
	b.u8(0x01)
	got := renderTestBlock(t, b.Bytes())
	want := ".计次循环首 (3, v620756993)\n\n.计次循环尾 ()"
	if got != want {
		t.Errorf("渲染 =\n%q\n期望\n%q", got, want)
	}
}

func TestParseSwitch(t *testing.T) {
	var b builder
	b.u8(0x6D) // 判断开始
	b.u8(0x6E)
	b.callPrefix(0, 0) // case 0 cond
	b.u8(0x36)
	b.u8(0x18)
	b.i16(0)
	b.u8(0x01)
	b.u8(0x53) // case blck ends with 0x53
	b.u8(0x6F) // 默认
	b.u8(0x54) // 判断结束
	b.u8(0x74)
	got := renderTestBlock(t, b.Bytes())
	want := ".判断开始 (假)\n\n.默认\n\n.判断结束"
	if got != want {
		t.Errorf("渲染 =\n%q\n期望\n%q", got, want)
	}
}

func TestParseTruncatedAndUnknown(t *testing.T) {
	// Truncated streams must return an error, never panic.
	cases := [][]byte{
		{0x6A},
		{0x6A, 0, 0},
		{0x6B},
		{0x70, 0, 0, 0, 0, 0xFF, 0xFF, 0, 0},
		{0x6D, 0x6E},
	}
	for i, data := range cases {
		if _, err := ParseStatementBlock(data, nil); err == nil {
			t.Errorf("样本 %d 截断输入应当返回错误", i)
		}
	}
	// Unknown statement/expression opcodes are rejected with a clear error.
	var b builder
	b.u8(0x6A)
	b.i32(1)
	b.i16(-2)
	b.i16(0)
	b.bstr("")
	b.bstr("")
	b.u8(0x36)
	b.u8(0xEE) // 未知表达式类型
	if _, err := ParseStatementBlock(b.Bytes(), nil); err == nil {
		t.Error("未知表达式类型应当返回错误")
	} else if !strings.Contains(err.Error(), "0xEE") {
		t.Errorf("错误信息应包含操作码: %v", err)
	}
}

func TestResolveUserNamesInRender(t *testing.T) {
	var b builder
	b.u8(0x6A)
	b.callPrefix(0x04000001, -2)
	b.u8(0x36)
	b.u8(0x38)        // 变量表达式
	b.i32(0x25000002) // 局部变量
	b.u8(0x39)        // 访问成员
	b.i32(3)          // 成员 id（解析后 -1）
	b.i32(0x00020002) // 支持库数据类型 id（lib=1, type=1）
	b.u8(0x37)
	b.u8(0x01)
	got := renderTestBlock(t, b.Bytes())
	want := "v67108865 (v620756994.member2)"
	if got != want {
		t.Errorf("渲染 = %q, 期望 %q", got, want)
	}
}

// TestParseDeepNestingIsBounded proves that a maliciously deep method body is
// rejected with an error instead of exhausting the stack.
func TestParseDeepNestingIsBounded(t *testing.T) {
	var b builder
	const depth = maxParseDepth + 200
	for i := 0; i < depth; i++ {
		b.u8(0x6C) // 如果真
		b.callPrefix(0, 0)
		b.u8(0x36)
		b.u8(0x18) // 逻辑字面量 真
		b.i16(-1)
		b.u8(0x01)
	}
	for i := 0; i < depth; i++ {
		b.u8(0x52) // 如果真结束
		b.u8(0x73)
	}
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("深层嵌套触发了 panic: %v", p)
		}
	}()
	if _, err := ParseStatementBlock(b.Bytes(), nil); err == nil {
		t.Fatal("超过深度上限的输入应当返回错误")
	}
}
