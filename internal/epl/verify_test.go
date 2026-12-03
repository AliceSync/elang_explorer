package epl

// Independent verification tests for the 易语言 project parser.
//
// Every expected value in this file was produced by the *Python* reference
// parser verify/reference.py (verify/expected.json), which is a from-scratch
// reimplementation of the public-domain C# QIQI.EProjectFile decoder.  Nothing
// here is derived from the Go parser, so a passing run is evidence that the two
// independent implementations agree on testdata/dns.e.
//
// The tests also check the parser's robustness contract: malformed, truncated
// and corrupted inputs must return an error instead of panicking, and all
// section payloads must be fully accounted for.
//
// Run with:
//     go test ./internal/epl -run 'TestVerify'
//
// Safety: the tests only read testdata/dns.e as pure data.  They never execute
// any 易语言 binary or module.

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
)

// verifyExpectedSHA256 is the SHA-256 of testdata/dns.e (from the Python
// reference run); it guards against the test data being replaced silently.
const verifyExpectedSHA256 = "aea4778876a2aeed5b16a77c17394ea09a3c6f27df18af727021f51d569f9514"

type verifySection struct {
	key          uint32
	name         string
	dataLength   int
	optional     bool
	index        int32
	infoChecksum uint32
	dataChecksum uint32
	offset       int64
	dataOffset   int64
}

// verifySections is the complete section table of dns.e, measured by the
// independent Python parser: key, decoded name, payload length, header flags,
// index and checksums.
var verifySections = []verifySection{
	{0x02007319, "系统信息段", 60, false, 1, 168217993, 393220, 8, 108},
	{0x01007319, "用户信息段", 156, true, 2, 207395624, 287907867, 168, 268},
	{0x04007319, "程序资源段", 249387, false, 3, 4260714092, 2801148815, 424, 524},
	{0x03007319, "程序段", 684100, false, 4, 4282518922, 396037334, 249911, 250011},
	{0x08007319, "初始模块段", 6, false, 5, 1149103067, 0, 934111, 934211},
	{0x0C007319, "易模块记录段", 136, false, 6, 732595356, 2489873828, 934217, 934317},
	{0x0B007319, "辅助信息段2", 320, true, 7, 169923065, 1073741944, 934453, 934553},
	{0x05007319, "可丢失程序段", 61, true, 8, 2978007749, 87434573, 934873, 934973},
	{0x09007319, "编辑信息段2", 59, true, 9, 331452857, 210307396, 935034, 935134},
	{0x0A007319, "辅助信息段1", 96, true, 10, 1529008291, 268435471, 935193, 935293},
	{0x07007319, "", 0, false, 11, 117469970, 0, 935389, 935489},
}

// verifyProjectCandidates are tried in order because `go test` runs with the
// package directory as the working directory (internal/epl), while some IDEs
// and `go test ./...` wrappers use the module root.
var verifyProjectCandidates = []string{
	"../../testdata/dns.e",
	"testdata/dns.e",
}

func loadVerifiedProject(t *testing.T) (*Document, []byte) {
	t.Helper()
	var data []byte
	var path string
	for _, candidate := range verifyProjectCandidates {
		if _, err := os.Stat(candidate); err != nil {
			continue
		}
		path = candidate
		var err error
		data, err = os.ReadFile(candidate)
		if err != nil {
			t.Fatalf("读取参考文件 %s: %v", candidate, err)
		}
		break
	}
	if data == nil {
		t.Skipf("参考文件 testdata/dns.e 不可用（已尝试 %v）", verifyProjectCandidates)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != verifyExpectedSHA256 {
		t.Fatalf("%s SHA-256 = %s, 期望 %s（测试数据被替换）",
			path, got, verifyExpectedSHA256)
	}
	doc, err := ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes(%s): %v", path, err)
	}
	return doc, data
}

// TestVerifySectionTable checks the section table against the Python reference,
// including names, lengths, header flags, checksums and offsets.
func TestVerifySectionTable(t *testing.T) {
	doc, data := loadVerifiedProject(t)
	if doc.Magic != ProjectMagic {
		t.Errorf("magic = %q, 期望 %q", doc.Magic, ProjectMagic)
	}
	if doc.FileSize != int64(len(data)) {
		t.Errorf("FileSize = %d, 文件实际长度 %d", doc.FileSize, len(data))
	}
	if len(doc.Sections) != len(verifySections) {
		t.Fatalf("段数 = %d, 期望 %d", len(doc.Sections), len(verifySections))
	}
	for i, want := range verifySections {
		got := doc.Sections[i]
		if got.Key != want.key {
			t.Errorf("段[%d] key = 0x%08X, 期望 0x%08X", i, got.Key, want.key)
		}
		if got.Name != want.name {
			t.Errorf("段[%d](0x%08X) name = %q, 期望 %q", i, got.Key, got.Name, want.name)
		}
		if got.DataLength != want.dataLength {
			t.Errorf("段[%d](%s) data_length = %d, 期望 %d",
				i, want.name, got.DataLength, want.dataLength)
		}
		if got.Optional != want.optional {
			t.Errorf("段[%d](%s) optional = %v, 期望 %v",
				i, want.name, got.Optional, want.optional)
		}
		if got.Index != want.index {
			t.Errorf("段[%d](%s) index = %d, 期望 %d", i, want.name, got.Index, want.index)
		}
		if got.InfoChecksum != want.infoChecksum {
			t.Errorf("段[%d](%s) info_checksum = %d, 期望 %d",
				i, want.name, got.InfoChecksum, want.infoChecksum)
		}
		if got.DataChecksum != want.dataChecksum {
			t.Errorf("段[%d](%s) data_checksum = %d, 期望 %d",
				i, want.name, got.DataChecksum, want.dataChecksum)
		}
		if got.Offset != want.offset {
			t.Errorf("段[%d](%s) offset = %d, 期望 %d", i, want.name, got.Offset, want.offset)
		}
		if got.DataOffset != want.dataOffset {
			t.Errorf("段[%d](%s) data_offset = %d, 期望 %d",
				i, want.name, got.DataOffset, want.dataOffset)
		}
	}
}

// TestVerifyAllSectionsConsumed proves that every byte of dns.e belongs to
// exactly one section and that every non-empty section was actually decoded.
func TestVerifyAllSectionsConsumed(t *testing.T) {
	doc, _ := loadVerifiedProject(t)
	if len(doc.Warnings) != 0 {
		t.Fatalf("解析 dns.e 出现非致命警告: %v", doc.Warnings)
	}
	var previousEnd int64
	for i, section := range doc.Sections {
		if i == 0 {
			if section.Offset != int64(len(ProjectMagic)) {
				t.Errorf("第一段段头偏移 = %d, 期望 %d（8 字节魔数之后）",
					section.Offset, len(ProjectMagic))
			}
			if section.DataOffset != section.Offset+100 {
				t.Errorf("第一段数据偏移 = %d, 期望 %d（段头偏移+100）",
					section.DataOffset, section.Offset+100)
			}
		}
		if i > 0 && section.Offset != previousEnd {
			t.Errorf("段[%d](%s) 起始偏移 = %d, 上一段结束于 %d（段表不连续）",
				i, section.Name, section.Offset, previousEnd)
		}
		if section.DataOffset != section.Offset+100 {
			t.Errorf("段[%d](%s) 数据偏移 = %d, 段头偏移+100 = %d",
				i, section.Name, section.DataOffset, section.Offset+100)
		}
		if section.DataLength < 0 {
			t.Errorf("段[%d](%s) data_length 为负: %d", i, section.Name, section.DataLength)
		}
		previousEnd = section.DataOffset + int64(section.DataLength)
		if previousEnd > doc.FileSize {
			t.Errorf("段[%d](%s) 越过文件末尾: %d > %d",
				i, section.Name, previousEnd, doc.FileSize)
		}
		// The end-of-file section has no payload and no decoder; every other
		// section of dns.e must have been decoded successfully.
		if section.Key != SectionEndOfFile && !section.Parsed {
			t.Errorf("段[%d](%s) 未被解析", i, section.Name)
		}
	}
	if previousEnd != doc.FileSize {
		t.Errorf("最后一段结束于 %d, 文件大小 %d（存在 trailing 数据）",
			previousEnd, doc.FileSize)
	}
	last := doc.Sections[len(doc.Sections)-1]
	if last.Key != SectionEndOfFile {
		t.Errorf("最后一段是 0x%08X, 期望 结束段 0x%08X", last.Key, SectionEndOfFile)
	}
	if last.DataLength != 0 {
		t.Errorf("结束段 data_length = %d, 期望 0", last.DataLength)
	}
}

// TestVerifyProgramInfo checks 系统信息段 and 用户信息段.
func TestVerifyProgramInfo(t *testing.T) {
	doc, _ := loadVerifiedProject(t)
	si := doc.SystemInfo
	if si == nil {
		t.Fatal("缺少系统信息段")
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"易系统版本", si.ESystemVersion, "4.0"},
		{"易系统主版本", si.ESystemMajor, 4},
		{"易系统次版本", si.ESystemMinor, 0},
		{"语言", si.Language, 1},
		{"格式版本", si.EProjectFormatVersion, "1.6"},
		{"格式主版本", si.FormatMajor, 1},
		{"格式次版本", si.FormatMinor, 6},
		{"文件类型", si.FileType, 1},
		{"是否源码工程", si.IsSource, true},
		{"是否模块", si.IsModule, false},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %v, 期望 %v", check.name, check.got, check.want)
		}
	}
	if si.LanguageName == "" || si.FileTypeName == "" {
		t.Errorf("语言/文件类型名称未填充: %+v", si)
	}
	pc := doc.ProjectConfig
	if pc == nil {
		t.Fatal("缺少用户信息段")
	}
	pcChecks := []struct {
		name string
		got  any
		want any
	}{
		{"程序名称", pc.Name, "dns快速替换器"},
		{"作者", pc.Author, "乐乐"},
		{"版权", pc.Copyright, "随便写的 没版权"},
		{"版本", pc.Version, "1.0.1.0"},
		{"写版本号", pc.WriteVersion, true},
	}
	for _, check := range pcChecks {
		if check.got != check.want {
			t.Errorf("%s = %v, 期望 %v", check.name, check.got, check.want)
		}
	}
	// The description holds the program intro/"@备注:" block; the copyright
	// text "随便写的 没版权" is a separate field and is asserted above.
	if !strings.Contains(pc.Description, "@备注:") ||
		!strings.Contains(pc.Description, "dns快速替换器") {
		t.Errorf("备注没有包含独立参考解析出的内容: %q", pc.Description)
	}
}

// TestVerifyStructureCounts checks all declaration/resource counts.
func TestVerifyStructureCounts(t *testing.T) {
	doc, _ := loadVerifiedProject(t)
	if doc.Resource == nil || doc.Code == nil {
		t.Fatal("资源段或程序段缺失")
	}
	if len(doc.Resource.Forms) != 1 {
		t.Errorf("窗口数 = %d, 期望 1", len(doc.Resource.Forms))
	}
	if len(doc.Resource.Forms) > 0 {
		form := doc.Resource.Forms[0]
		if form.Name != "_启动窗口" || form.ClassHex != "0x1901000A" {
			t.Errorf("窗口 = %q class=%s, 期望 _启动窗口/0x1901000A",
				form.Name, form.ClassHex)
		}
		if len(form.Elements) != 10 {
			t.Errorf("窗口控件数 = %d, 期望 10", len(form.Elements))
		}
		var elementNames []string
		for _, elem := range form.Elements {
			elementNames = append(elementNames, elem.Name)
			if elem.Kind != "控件" {
				t.Errorf("控件 %q kind = %q, 期望 控件", elem.Name, elem.Kind)
			}
			if elem.Name == "皮肤" && elem.ExtensionDataSize != 209513 {
				t.Errorf("皮肤控件 ExtensionDataSize = %d, 期望 209513",
					elem.ExtensionDataSize)
			}
		}
		wantNames := []string{"", "dns114", "谷歌dns", "阿里dns", "百度dns",
			"修改", "主用dns", "状态", "备用dns", "皮肤"}
		if strings.Join(elementNames, ",") != strings.Join(wantNames, ",") {
			t.Errorf("控件名称 = %v, 期望 %v", elementNames, wantNames)
		}
		// 网页框 (数据 65537, 空名称) parent/children relationships are empty.
		if len(form.Elements[0].Children) != 0 {
			t.Errorf("窗口本身 Children = %v, 期望空", form.Elements[0].Children)
		}
	}

	constants := doc.Resource.Constants
	if len(constants) != 184 {
		t.Errorf("常量数 = %d, 期望 184", len(constants))
	}
	numeric, text := 0, 0
	for _, constant := range constants {
		switch constant.Kind {
		case ConstantNumber:
			numeric++
		case ConstantText:
			text++
		case ConstantImage:
			t.Errorf("常量 %q: dns.e 不应包含图片常量", constant.Name)
		case ConstantSound:
			t.Errorf("常量 %q: dns.e 不应包含声音常量", constant.Name)
		}
	}
	if numeric != 87 || text != 97 {
		t.Errorf("常量类型数量 = 数值 %d / 文本 %d, 期望 87 / 97", numeric, text)
	}

	code := doc.Code
	if len(code.Classes) != 41 {
		t.Errorf("程序集数 = %d, 期望 41", len(code.Classes))
	}
	if len(code.Methods) != 1779 {
		t.Errorf("子程序数 = %d, 期望 1779", len(code.Methods))
	}
	if len(code.GlobalVariables) != 6 {
		t.Errorf("全局变量数 = %d, 期望 6", len(code.GlobalVariables))
	}
	if len(code.Structs) != 20 {
		t.Errorf("数据类型数 = %d, 期望 20", len(code.Structs))
	}
	if len(code.DllDeclares) != 559 {
		t.Errorf("DLL 命令数 = %d, 期望 559", len(code.DllDeclares))
	}
	if len(code.Libraries) != 3 {
		t.Errorf("支持库数 = %d, 期望 3", len(code.Libraries))
	}
	if len(doc.Dependencies) != 1 {
		t.Fatalf("依赖模块数 = %d, 期望 1", len(doc.Dependencies))
	}
	dep := doc.Dependencies[0]
	if dep.Name != "精易模块" ||
		dep.Path != `C:\Users\乐乐\Desktop\编辑器\精易模块.ec` ||
		dep.InfoVersion != 2 ||
		dep.FileSize != 2015603 ||
		len(dep.DefinedIds) != 6 ||
		dep.ReExport {
		t.Errorf("依赖模块 = %+v, 与独立参考不一致", dep)
	}
}

// TestVerifyNames checks representative names resolved by the parser.
func TestVerifyNames(t *testing.T) {
	doc, _ := loadVerifiedProject(t)
	if doc.Code == nil || doc.Resource == nil {
		t.Fatal("程序段或资源段缺失")
	}
	if len(doc.Code.Classes) > 0 && doc.Code.Classes[0].Name != "窗口程序集_启动窗口" {
		t.Errorf("第一个程序集名称 = %q, 期望 窗口程序集_启动窗口",
			doc.Code.Classes[0].Name)
	}
	methodNames := make(map[string]bool, len(doc.Code.Methods))
	methodIDs := make(map[int]bool, len(doc.Code.Methods))
	for _, method := range doc.Code.Methods {
		methodNames[method.Name] = true
		methodIDs[method.Id] = true
	}
	for _, want := range []string{"__启动窗口_创建完毕", "_百度dns_左键单击", "ping"} {
		if !methodNames[want] {
			t.Errorf("缺少子程序 %q", want)
		}
	}
	// Every method id referenced by a class must resolve.
	for _, class := range doc.Code.Classes {
		for _, id := range class.Methods {
			if !methodIDs[id] {
				t.Errorf("程序集 %q 引用了不存在的子程序 0x%08X", class.Name, id)
			}
		}
	}
	// Event indices must point at existing methods; the first one is the
	// startup-window creation handler.
	if len(doc.EventIndices) != 6 {
		t.Fatalf("event_indices 数量 = %d, 期望 6", len(doc.EventIndices))
	}
	if doc.EventIndices[0].MethodID == 0 || !methodIDs[doc.EventIndices[0].MethodID] {
		t.Errorf("event_indices[0] 指向不存在的子程序: %+v", doc.EventIndices[0])
	}
	// Optional sections measured by the independent parser.
	if len(doc.ClassPublicities) != 40 {
		t.Errorf("class_publicities 数量 = %d, 期望 40", len(doc.ClassPublicities))
	}
	if len(doc.EditorTabs) != 3 {
		t.Errorf("editor_tabs 数量 = %d, 期望 3", len(doc.EditorTabs))
	}
	if doc.Losable == nil || doc.Losable.OutFile != `C:\Users\乐乐\Desktop\dns.exe` {
		t.Errorf("losable.OutFile = %+v, 期望 C:\\Users\\乐乐\\Desktop\\dns.exe", doc.Losable)
	}
	if len(doc.InitEC.ECNames) != 0 || len(doc.InitEC.InitMethods) != 0 {
		t.Errorf("初始模块段应为空: %+v", doc.InitEC)
	}
}

// TestVerifyMethodBodies verifies that every 子程序 body is decoded.  dns.e has
// two kinds of bodies (measured by the independent Python parser):
//
//   - 1772 module interface stubs whose ExpressionData is the 19-byte empty-call
//     placeholder 6a 00000000 ffff 00...36 01; they parse into a statement block
//     that renders as an empty string;
//   - 7 real handlers (the startup window and its buttons) whose ExpressionData
//     is 261..750 bytes and which must render non-empty CodeText.
//
// "decoded" is therefore checked with MethodInfo.Code != nil, not with a
// non-empty CodeText.  No method may report a ParseError for dns.e.
func TestVerifyMethodBodies(t *testing.T) {
	doc, _ := loadVerifiedProject(t)
	code := doc.Code
	if code == nil {
		t.Fatal("缺少程序段")
	}
	if len(code.Methods) != 1779 {
		t.Fatalf("子程序数 = %d, 期望 1779", len(code.Methods))
	}
	// Every method has a non-empty expression bytecode blob (independent data).
	withCode := 0
	for _, method := range code.Methods {
		if method.CodeData.ExpressionDataSize > 0 {
			withCode++
		}
	}
	if withCode != 1779 {
		t.Errorf("有字节码的子程序 = %d, 期望 1779", withCode)
	}
	// The first method's six reference tables were measured independently.
	first := code.Methods[0]
	if first.Id != 0x0401000B || first.Name != "__启动窗口_创建完毕" {
		t.Errorf("第一个子程序 = 0x%08X %q, 期望 0x0401000B __启动窗口_创建完毕",
			first.Id, first.Name)
	}
	wantSizes := [6]int{20, 9, 8, 24, 0, 279}
	gotSizes := [6]int{
		first.CodeData.LineOffsetSize, first.CodeData.BlockOffsetSize,
		first.CodeData.MethodReferenceSize, first.CodeData.VariableReferenceSize,
		first.CodeData.ConstantReferenceSize, first.CodeData.ExpressionDataSize,
	}
	if gotSizes != wantSizes {
		t.Errorf("第一个子程序代码表大小 = %v, 期望 %v", gotSizes, wantSizes)
	}

	if codeTextBuilder == nil {
		t.Skipf("代码渲染器尚未注册（internal/codedata 未合入）；合入后本测试将校验 1779 个子程序的解析结果")
	}

	// Independent expectation: exactly these 7 methods have real bytecode
	// (ExpressionDataSize != 19); all other methods are 19-byte empty stubs.
	wantRendered := map[string]bool{
		"__启动窗口_创建完毕":  true,
		"_百度dns_左键单击":  true,
		"_dns114_左键单击": true,
		"_谷歌dns_左键单击":  true,
		"_阿里dns_左键单击":  true,
		"ping":         true,
		"_修改_左键单击":     true,
	}
	var undecoded, withParseError, rendered, emptyStubText []string
	for _, method := range code.Methods {
		if method.Code == nil {
			undecoded = append(undecoded, method.Name)
		}
		if strings.TrimSpace(method.ParseError) != "" {
			withParseError = append(withParseError, method.Name+": "+method.ParseError)
		}
		hasText := strings.TrimSpace(method.CodeText) != ""
		if hasText {
			rendered = append(rendered, method.Name)
		}
		if method.CodeData.ExpressionDataSize == 19 {
			// 19-byte empty-call placeholder: decoded but renders as "".
			if hasText {
				emptyStubText = append(emptyStubText,
					fmt.Sprintf("%s: %q", method.Name, method.CodeText))
			}
		} else if !hasText {
			t.Errorf("有实际字节码的子程序 %q (ExpressionDataSize=%d) 未渲染出 CodeText",
				method.Name, method.CodeData.ExpressionDataSize)
		}
		if wantRendered[method.Name] != hasText {
			t.Errorf("子程序 %q: CodeText 非空 = %v, 独立参考期望 %v",
				method.Name, hasText, wantRendered[method.Name])
		}
	}
	if len(undecoded) > 0 {
		show := undecoded
		if len(show) > 10 {
			show = show[:10]
		}
		t.Errorf("%d 个子程序未解码（Code == nil，示例: %v）", len(undecoded), show)
	}
	if len(withParseError) > 0 {
		show := withParseError
		if len(show) > 10 {
			show = show[:10]
		}
		t.Errorf("%d 个子程序报告 ParseError: %v", len(withParseError), show)
	}
	if len(emptyStubText) > 0 {
		show := emptyStubText
		if len(show) > 10 {
			show = show[:10]
		}
		t.Errorf("%d 个 19 字节空占位子程序不应渲染出文本: %v",
			len(emptyStubText), show)
	}
	if len(rendered) != len(wantRendered) {
		t.Errorf("渲染出文本的子程序 = %d, 期望 %d: %v",
			len(rendered), len(wantRendered), rendered)
	}
	t.Logf("已解码 %d/%d 个子程序；其中 %d 个渲染出代码文本: %v；1772 个为 19 字节空占位",
		len(code.Methods)-len(undecoded), len(code.Methods), len(rendered), rendered)
}

// safeParse runs ParseBytes and converts any panic into a value so tests can
// assert the parser never panics on untrusted input.
func safeParse(data []byte) (doc *Document, err error, panicked any) {
	defer func() {
		if p := recover(); p != nil {
			panicked = p
			doc, err = nil, nil
		}
	}()
	doc, err = ParseBytes(data)
	return doc, err, nil
}

// TestVerifyTruncatedInputs feeds every prefix of dns.e that ends at or near a
// section boundary to the parser.  A truncated project must produce an error,
// and must never panic.
func TestVerifyTruncatedInputs(t *testing.T) {
	doc, data := loadVerifiedProject(t)

	prefixes := map[int]bool{
		0: true, 1: true, 7: true, 8: true, 9: true,
		50: true, 99: true, 100: true, 107: true, 108: true, 109: true,
		len(data) - 1: true,
	}
	for k := 1; k < 8; k++ {
		prefixes[len(data)*k/8] = true
	}
	for _, section := range doc.Sections {
		for _, n := range []int64{
			section.Offset - 1, section.Offset,
			section.DataOffset - 1, section.DataOffset,
			section.DataOffset + 1,
			section.DataOffset + int64(section.DataLength) - 1,
		} {
			if n > 0 && n < int64(len(data)) {
				prefixes[int(n)] = true
			}
		}
	}
	lengths := make([]int, 0, len(prefixes))
	for n := range prefixes {
		lengths = append(lengths, n)
	}
	// Sort for deterministic failure output.
	for i := 1; i < len(lengths); i++ {
		for j := i; j > 0 && lengths[j-1] > lengths[j]; j-- {
			lengths[j-1], lengths[j] = lengths[j], lengths[j-1]
		}
	}

	for _, n := range lengths {
		prefix := data[:n]
		if _, err, panicked := safeParse(prefix); panicked != nil {
			t.Fatalf("截断到 %d 字节时 panic: %v", n, panicked)
		} else if err == nil {
			t.Errorf("截断到 %d 字节应当返回错误", n)
		}
	}
}

// TestVerifyCorruptedInputs checks that structurally corrupted files are
// rejected and that arbitrary byte corruption never panics.
func TestVerifyCorruptedInputs(t *testing.T) {
	_, data := loadVerifiedProject(t)

	type corruption struct {
		name   string
		mutate func([]byte) []byte
	}
	// Structural corruption that makes the section table impossible to walk:
	// magic/header-magic damage, length overflow, or a lost 结束段.  The parser
	// must report an error (and never panic).
	structural := []corruption{
		{"文件 magic 损坏", func(b []byte) []byte {
			b[0] = 'X'
			return b
		}},
		{"magic 末字节损坏", func(b []byte) []byte {
			b[7] = '!'
			return b
		}},
		{"段头 magic 损坏", func(b []byte) []byte {
			b[8] = 0xFE
			return b
		}},
		{"首段 data_length 溢出", func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[8+56:], 0x7FFFFF00)
			return b
		}},
		{"程序段 data_length 溢出", func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[249911+56:], 0x7FFFFFFF)
			return b
		}},
		{"结束段 key 被篡改", func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[len(b)-100+8:], uint32(SectionCode))
			return b
		}},
	}
	for _, test := range structural {
		corrupted := test.mutate(append([]byte(nil), data...))
		_, err, panicked := safeParse(corrupted)
		if panicked != nil {
			t.Errorf("%s: panic: %v", test.name, panicked)
			continue
		}
		if err == nil {
			t.Errorf("%s: 应当返回错误", test.name)
		}
	}

	// Corruption that the reference implementation tolerates with a warning:
	// an unknown section key is kept as a raw GeneralSection, and a zero-length
	// first section is a payload/decoding problem, not a container problem.
	// Either a clean error or a document with warnings is acceptable, but the
	// parse must not panic and must not silently lose the warning.
	tolerant := []corruption{
		{"首段 key 被篡改", func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[8+8:], 0x00000000)
			return b
		}},
		{"首段 data_length 为 0", func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[8+56:], 0)
			return b
		}},
	}
	for _, test := range tolerant {
		corrupted := test.mutate(append([]byte(nil), data...))
		doc, err, panicked := safeParse(corrupted)
		if panicked != nil {
			t.Errorf("%s: panic: %v", test.name, panicked)
			continue
		}
		if err == nil && (doc == nil || len(doc.Warnings) == 0) {
			t.Errorf("%s: 被容忍但没有记录任何 warning", test.name)
		}
	}

	// Arbitrary single-byte corruption (payload or header) must never panic.
	// Whether the parser recovers or rejects the file is both acceptable.
	for i := 0; i < 16; i++ {
		offset := len(data)*i/16 + 17
		if offset >= len(data) {
			continue
		}
		corrupted := append([]byte(nil), data...)
		corrupted[offset] ^= 0x5A
		_, _, panicked := safeParse(corrupted)
		if panicked != nil {
			t.Errorf("字节 0x%X 损坏时 panic: %v", offset, panicked)
		}
	}

	// Garbage containers and degenerate inputs must return errors, not panic.
	degenerate := [][]byte{
		nil,
		{},
		[]byte("CNWTEPRG"),
		append([]byte("CNWTEPRG"), make([]byte, 99)...),
		append([]byte("CNWTEPRG"), make([]byte, 100)...),
		append([]byte("NOTEPRG!"), make([]byte, 200)...),
	}
	for i, blob := range degenerate {
		_, err, panicked := safeParse(blob)
		if panicked != nil {
			t.Errorf("退化输入[%d] panic: %v", i, panicked)
			continue
		}
		if err == nil {
			t.Errorf("退化输入[%d] (len=%d) 应当返回错误", i, len(blob))
		}
	}
}

// TestVerifyMinimalProject parses the smallest valid container: magic plus an
// empty end-of-file section.  The section table must be fully consumed.
func TestVerifyMinimalProject(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString(ProjectMagic)
	header := make([]byte, 100)
	binary.LittleEndian.PutUint32(header[0:], sectionHeaderMagic)
	binary.LittleEndian.PutUint32(header[8:], SectionEndOfFile)
	buf.Write(header)

	doc, err, panicked := safeParse(buf.Bytes())
	if panicked != nil {
		t.Fatalf("最小工程解析 panic: %v", panicked)
	}
	if err != nil {
		t.Fatalf("最小工程应当可解析: %v", err)
	}
	if len(doc.Sections) != 1 || doc.Sections[0].Key != SectionEndOfFile {
		t.Fatalf("最小工程段表 = %+v", doc.Sections)
	}
	if doc.Sections[0].DataLength != 0 {
		t.Errorf("结束段 data_length = %d, 期望 0", doc.Sections[0].DataLength)
	}
}
