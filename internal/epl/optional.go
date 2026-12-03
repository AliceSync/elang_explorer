package epl

// This file decodes the project's optional metadata sections. They are not
// needed to understand the code, but showing them makes the browser complete.

func parseInitECSection(r *reader) (*InitECSection, error) {
	s := &InitECSection{}
	s.ECNames = r.stringsWithMfcCount()
	s.InitMethods = intsFromInt32s(r.int32sWithByteSizePrefix())
	return s, nil
}

func parseConfigExSection(r *reader) (*ConfigExSection, error) {
	s := &ConfigExSection{}
	s.ExternalFilePaths = r.stringsWithMfcCount()
	s.ECPassword = r.stringWithLengthPrefix()
	s.ECPasswordTips = r.stringWithLengthPrefix()
	return s, nil
}

func parseConditionalSection(r *reader) (*ConditionalSection, error) {
	s := &ConditionalSection{ActivatedScheme: mustI32(r)}
	names := r.stringsWithMfcCount()
	features := r.stringsWithMfcCount()
	n := len(names)
	if len(features) > n {
		n = len(features)
	}
	for i := 0; i < n; i++ {
		scheme := CompilationScheme{}
		if i < len(names) {
			scheme.Name = names[i]
		}
		if i < len(features) {
			scheme.Features = features[i]
		}
		s.Schemes = append(s.Schemes, scheme)
	}
	return s, nil
}

func parseFolderSection(r *reader) ([]CodeFolder, error) {
	r.i32() // allocated key
	var folders []CodeFolder
	for r.remaining() > 0 {
		f := CodeFolder{}
		f.Expand = r.i32() != 0
		f.Key = mustI32(r)
		f.ParentKey = mustI32(r)
		f.Name = r.stringWithLengthPrefix()
		children := r.int32sWithFixedLength(mustI32(r) / 4)
		f.Children = intsFromInt32s(children)
		folders = append(folders, f)
	}
	return folders, nil
}

func parseClassPublicitySection(r *reader) ([]ClassPublicity, error) {
	count := r.remaining() / 8
	out := make([]ClassPublicity, 0, count)
	for i := 0; i < count; i++ {
		out = append(out, ClassPublicity{Class: mustI32(r), Flags: mustI32(r)})
	}
	return out, nil
}

func parseEventIndicesSection(r *reader) ([]EventIndex, error) {
	count := r.remaining() / 16
	out := make([]EventIndex, 0, count)
	for i := 0; i < count; i++ {
		out = append(out, EventIndex{
			FormID:   mustI32(r),
			UnitID:   mustI32(r),
			EventID:  mustI32(r),
			MethodID: mustI32(r),
		})
	}
	return out, nil
}

func parseEPackageInfoSection(r *reader) ([]string, error) {
	var out []string
	for r.remaining() > 0 {
		out = append(out, r.stringWithLengthPrefix())
	}
	return out, nil
}

// editorTabNames maps the editor tab type ids of the reference implementation
// to human readable names.
var editorTabNames = map[byte]string{
	1: "程序集",
	2: "数据类型",
	3: "全局变量",
	4: "DLL命令",
	5: "窗口设计器",
	6: "常量",
	7: "图片资源",
	8: "声音资源",
}

func parseEditorInfoSection(r *reader) ([]EditorTab, error) {
	count := mustI32(r)
	if count < 0 {
		r.fail("negative editor tab count %d", count)
	}
	count++ // the reference implementation stores count-1
	var tabs []EditorTab
	for i := 0; i < count; i++ {
		data := r.bytesWithLengthPrefix()
		tab := EditorTab{DataSize: len(data)}
		if len(data) > 0 {
			tab.TypeID = data[0]
			tab.Data = data[1:]
			tab.DataSize = len(tab.Data)
			tab.TypeName = editorTabNames[tab.TypeID]
			if tab.TypeName == "" {
				tab.TypeName = "未知"
			}
		}
		tabs = append(tabs, tab)
	}
	return tabs, nil
}

func parseLosableSection(r *reader) (*LosableSection, error) {
	s := &LosableSection{OutFile: r.stringWithLengthPrefix()}
	count := mustI32(r)
	size := mustI32(r)
	end := r.pos + int(size)
	if count < 0 || size < 0 || end > len(r.data) || end < r.pos {
		r.fail("invalid removed-definition table (count=%d size=%d)", count, size)
	}
	ids := r.int32sWithFixedLength(int(count))
	r.int32sWithFixedLength(int(count)) // name codes, checked by reference impl
	offsets := r.int32sWithFixedLength(int(count))
	start := r.pos
	for i := range ids {
		pos := start + int(offsets[i])
		if pos < start || pos >= end {
			r.fail("removed definition offset out of range")
		}
		r.pos = pos
		s.RemovedDefinitions = append(s.RemovedDefinitions, RemovedDefinition{
			Id:   int(ids[i]),
			Name: r.cString(),
		})
	}
	r.pos = end
	return s, nil
}

func intsFromInt32s(in []int32) []int {
	if in == nil {
		return nil
	}
	out := make([]int, len(in))
	for i, v := range in {
		out[i] = int(v)
	}
	return out
}
