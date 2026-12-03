package epl

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testProjectPath finds the reference project both when `go test` runs in the
// package directory and from the module root.
func testProjectPath() string {
	for _, p := range []string{"testdata/dns.e", "../../testdata/dns.e"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "testdata/dns.e"
}

func loadTestProject(t *testing.T) *Document {
	t.Helper()
	path := testProjectPath()
	if _, err := os.Stat(path); err != nil {
		t.Skipf("参考文件不存在: %v", err)
	}
	doc, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile(%s): %v", path, err)
	}
	return doc
}

func TestCoreSectionTable(t *testing.T) {
	doc := loadTestProject(t)
	if len(doc.Sections) != 11 {
		t.Fatalf("段数 = %d, 期望 11", len(doc.Sections))
	}
	want := []uint32{
		SectionSystemInfo, SectionProjectConfig, SectionResource, SectionCode,
		SectionInitEC, SectionECDependencies, SectionClassPublicity, SectionLosable,
		SectionEditorInfo, SectionEventIndices, SectionEndOfFile,
	}
	for i, k := range want {
		if doc.Sections[i].Key != k {
			t.Errorf("第 %d 段 key = 0x%08X, 期望 0x%08X", i, doc.Sections[i].Key, k)
		}
	}
	// Every section payload must be fully accounted for by the file size.
	var end int64
	for _, s := range doc.Sections {
		if s.DataOffset+int64(s.DataLength) > end {
			end = s.DataOffset + int64(s.DataLength)
		}
	}
	if end != doc.FileSize {
		t.Errorf("段数据结束于 %d, 文件大小 %d", end, doc.FileSize)
	}
	name := doc.Sections[0].Name
	if name != "系统信息段" {
		t.Errorf("第 0 段名称 = %q, 期望 系统信息段", name)
	}
	if !doc.Sections[3].Parsed {
		t.Error("程序段没有标记为已解析")
	}
	if len(doc.Warnings) != 0 {
		t.Errorf("解析 dns.e 出现意外警告: %v", doc.Warnings)
	}
}

func TestCoreSystemAndProjectInfo(t *testing.T) {
	doc := loadTestProject(t)
	if doc.SystemInfo == nil {
		t.Fatal("缺少系统信息段")
	}
	if doc.SystemInfo.ESystemVersion != "4.0" {
		t.Errorf("易版本 = %q, 期望 4.0", doc.SystemInfo.ESystemVersion)
	}
	if doc.SystemInfo.Language != 1 || doc.SystemInfo.LanguageName == "" {
		t.Errorf("语言 = %d (%q), 期望 GBK", doc.SystemInfo.Language, doc.SystemInfo.LanguageName)
	}
	if !doc.SystemInfo.IsSource || doc.SystemInfo.IsModule {
		t.Errorf("文件类型判断错误: %+v", doc.SystemInfo)
	}
	if doc.ProjectConfig == nil {
		t.Fatal("缺少用户信息段")
	}
	if doc.ProjectConfig.Name != "dns快速替换器" {
		t.Errorf("程序名称 = %q", doc.ProjectConfig.Name)
	}
	if doc.ProjectConfig.Author != "乐乐" {
		t.Errorf("作者 = %q", doc.ProjectConfig.Author)
	}
	if !bytes.Contains([]byte(doc.ProjectConfig.Description), []byte("@备注:")) {
		t.Errorf("程序描述 = %q", doc.ProjectConfig.Description)
	}
	if doc.ProjectConfig.Copyright != "随便写的 没版权" {
		t.Errorf("版权 = %q", doc.ProjectConfig.Copyright)
	}
}

func TestCoreResourceAndCode(t *testing.T) {
	doc := loadTestProject(t)
	if doc.Resource == nil || doc.Code == nil {
		t.Fatal("资源段或程序段缺失")
	}
	if len(doc.Resource.Forms) != 1 {
		t.Errorf("窗口数 = %d, 期望 1", len(doc.Resource.Forms))
	}
	if len(doc.Resource.Forms) > 0 {
		f := doc.Resource.Forms[0]
		if f.Name != "_启动窗口" {
			t.Errorf("窗口名 = %q", f.Name)
		}
		if len(f.Elements) == 0 {
			t.Error("窗口没有控件")
		}
	}
	if len(doc.Resource.Constants) != 184 {
		t.Errorf("常量数 = %d, 期望 184", len(doc.Resource.Constants))
	}
	if len(doc.Code.Classes) != 41 {
		t.Errorf("程序集数 = %d, 期望 41", len(doc.Code.Classes))
	}
	if len(doc.Code.Methods) != 1779 {
		t.Errorf("子程序数 = %d, 期望 1779", len(doc.Code.Methods))
	}
	if len(doc.Code.Libraries) != 3 {
		t.Errorf("支持库数 = %d, 期望 3", len(doc.Code.Libraries))
	}
	ids := make(map[int]struct{}, len(doc.Code.Methods))
	for _, m := range doc.Code.Methods {
		ids[m.Id] = struct{}{}
	}
	for _, c := range doc.Code.Classes {
		for _, id := range c.Methods {
			if _, ok := ids[id]; !ok {
				t.Errorf("程序集 %q 引用了不存在的子程序 0x%08X", c.Name, id)
			}
		}
	}
	if len(doc.Dependencies) != 1 || doc.Dependencies[0].Name != "精易模块" {
		t.Errorf("依赖模块 = %+v", doc.Dependencies)
	}
}

func TestCoreNameResolution(t *testing.T) {
	doc := loadTestProject(t)
	// Method names must resolve.
	if got := doc.UserName(0x04000000 | 5); got == "" {
		t.Error("UserName 返回空")
	}
	if got := doc.DataTypeName(DataTypeInt); got != "整数型" {
		t.Errorf("DataTypeName(整数型) = %q", got)
	}
	if got := doc.DataTypeName(DataTypeString); got != "文本型" {
		t.Errorf("DataTypeName(文本型) = %q", got)
	}
	if got := doc.DataTypeName(DataTypeVoid); got != "" {
		t.Errorf("DataTypeName(无返回值) = %q", got)
	}
}

// buildMinimalProject builds a container with only the end-of-file section.
func buildMinimalProject() []byte {
	var buf bytes.Buffer
	buf.WriteString(ProjectMagic)
	header := make([]byte, 100)
	binary.LittleEndian.PutUint32(header[0:], sectionHeaderMagic)
	binary.LittleEndian.PutUint32(header[8:], SectionEndOfFile)
	dataLen := 0
	binary.LittleEndian.PutUint32(header[56:], uint32(dataLen))
	buf.Write(header)
	return buf.Bytes()
}

func TestCoreMinimalAndMalformedInputs(t *testing.T) {
	if _, err := ParseBytes([]byte("not a project file")); err == nil {
		t.Error("非项目文件应当返回错误")
	}
	if _, err := ParseBytes(buildMinimalProject()); err != nil {
		t.Errorf("只有结束段的空工程应当可解析: %v", err)
	}

	data, err := os.ReadFile(testProjectPath())
	if err != nil {
		t.Skipf("读取参考文件失败: %v", err)
	}
	// Truncated files must return an error, not panic.
	for _, n := range []int{0, 7, 8, 50, 107, 108, 200, len(data) / 2, len(data) - 1} {
		n := n
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("解析截断文件(长度 %d)时 panic: %v", n, p)
				}
			}()
			if _, err := ParseBytes(data[:n]); err == nil {
				t.Errorf("截断到 %d 字节应当返回错误", n)
			}
		}()
	}
	// A corrupted section magic must be rejected.
	bad := append([]byte(nil), data...)
	binary.LittleEndian.PutUint32(bad[8:], 0xDEADBEEF)
	if _, err := ParseBytes(bad); err == nil {
		t.Error("损坏的段 magic 应当返回错误")
	}
}

func TestCoreFileHelpers(t *testing.T) {
	if _, err := ParseFile(filepath.Join(t.TempDir(), "missing.e")); err == nil {
		t.Error("不存在的文件应当返回错误")
	}
	doc := loadTestProject(t)
	if doc.MethodByID(0) != nil || doc.ClassByID(0) != nil || doc.FormByID(0) != nil {
		t.Error("不存在的 id 应当返回 nil")
	}
	if doc.MethodByID(doc.Code.Methods[0].Id) == nil {
		t.Error("MethodByID 查不到第一个子程序")
	}
	if doc.ClassMethods(&doc.Code.Classes[0]) == nil {
		t.Error("ClassMethods 返回 nil")
	}
	if doc.RawSection(SectionCode) == nil {
		t.Error("RawSection(程序段) 为空")
	}
}

// TestCoreCodeRendering checks that every method body of dns.e is decoded into
// a statement tree. Module-interface methods contain an empty-call placeholder
// and render as an empty string, which is expected; the window class methods
// contain the real program logic and must render as text.
func TestCoreCodeRendering(t *testing.T) {
	doc := loadTestProject(t)
	if doc.Code == nil {
		t.Fatal("程序段缺失")
	}
	var rendered, failed int
	for _, m := range doc.Code.Methods {
		if m.Code == nil {
			failed++
			t.Errorf("子程序 %q 没有解析出语句树（ParseError=%q）", m.Name, m.ParseError)
			continue
		}
		if m.CodeText != "" {
			rendered++
		}
	}
	if failed != 0 {
		t.Errorf("%d 个子程序代码解析失败", failed)
	}
	if rendered != 7 {
		t.Errorf("有可读代码文本的子程序数 = %d, 期望 7", rendered)
	}
	// Spot-check the rendered syntax of the program's own window class.
	window := doc.MethodByID(doc.Code.Methods[0].Id)
	_ = window
	var logic string
	for _, name := range []string{"__启动窗口_创建完毕", "ping", "_修改_左键单击"} {
		found := false
		for _, m := range doc.Code.Methods {
			if m.Name == name {
				found = true
				logic += m.CodeText
			}
		}
		if !found {
			t.Errorf("找不到子程序 %q", name)
		}
	}
	for _, want := range []string{".如果真 (", ".如果真结束", "ping ()", "“开始初始化...”"} {
		if !strings.Contains(logic, want) {
			t.Errorf("渲染代码缺少 %q\n%s", want, logic)
		}
	}
}

func TestCoreEncryptedFileRejected(t *testing.T) {
	data := make([]byte, 16)
	copy(data, "WTLE")
	binary.LittleEndian.PutUint32(data[4:], 1)
	if _, err := ParseBytes(data); err == nil {
		t.Fatal("加密工程应当返回明确错误")
	} else if !strings.Contains(err.Error(), "加密") {
		t.Errorf("错误信息应说明不支持加密工程: %v", err)
	}
}

// TestCoreSourceText checks the IDE-style text-code rendering used by the
// "IDE 风格源码" view and the --dump-source CLI mode.
func TestCoreSourceText(t *testing.T) {
	doc := loadTestProject(t)
	src := doc.SourceText()
	if src == "" {
		t.Fatal("SourceText 为空")
	}
	for _, want := range []string{".版本 2", ".程序集 窗口程序集_启动窗口", ".数据类型 ", ".DLL命令 ", ".常量 "} {
		if !strings.Contains(src, want) {
			t.Errorf("IDE 源码缺少 %q", want)
		}
	}
	for _, want := range []string{"__启动窗口_创建完毕", "ping", "系统核心支持库", "精易模块"} {
		if !strings.Contains(src, want) {
			t.Errorf("IDE 源码缺少 %q", want)
		}
	}
	count := func(prefix string) int {
		n := 0
		for _, line := range strings.Split(src, "\n") {
			if strings.HasPrefix(line, prefix) {
				n++
			}
		}
		return n
	}
	if got := count(".子程序 "); got != len(doc.Code.Methods) {
		t.Errorf(".子程序 行数 = %d, 期望 %d", got, len(doc.Code.Methods))
	}
	if got := count(".DLL命令 "); got != len(doc.Code.DllDeclares) {
		t.Errorf(".DLL命令 行数 = %d, 期望 %d", got, len(doc.Code.DllDeclares))
	}
	if got := count(".数据类型 "); got != len(doc.Code.Structs) {
		t.Errorf(".数据类型 行数 = %d, 期望 %d", got, len(doc.Code.Structs))
	}
	if got := count(".常量 "); got != len(doc.Resource.Constants) {
		t.Errorf(".常量 行数 = %d, 期望 %d", got, len(doc.Resource.Constants))
	}
	// The window class source must contain its declarations and rendered code.
	class := doc.Code.Classes[0]
	classSrc := doc.SourceTextForClass(&class)
	if !strings.Contains(classSrc, ".程序集 ") || !strings.Contains(classSrc, ".子程序 ") {
		t.Errorf("程序集源码缺少声明: %q", classSrc[:min(len(classSrc), 200)])
	}
}
