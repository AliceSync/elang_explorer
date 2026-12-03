package epl

import "time"

// Document is a fully parsed 易语言 project file.
//
// Parsing is read-only and never executes any content of the file. Fields that
// this implementation does not understand are still exposed through Sections,
// whose raw payloads are kept in memory only.
type Document struct {
	Path     string `json:"path,omitempty"`
	FileSize int64  `json:"file_size"`
	SHA256   string `json:"sha256,omitempty"`
	Magic    string `json:"magic"`

	// Sections lists every section header in file order, including the
	// end-of-file section.
	Sections []SectionInfo `json:"sections"`

	SystemInfo    *SystemInfo      `json:"system_info,omitempty"`
	ProjectConfig *ProjectConfig   `json:"project_config,omitempty"`
	Resource      *ResourceSection `json:"resource,omitempty"`
	Code          *CodeSection     `json:"code,omitempty"`

	Dependencies []ECDependency `json:"dependencies,omitempty"`

	// Optional sections. They are only present when the corresponding section
	// exists in the file.
	InitEC             *InitECSection      `json:"initial_modules,omitempty"`
	ConfigEx           *ConfigExSection    `json:"config_ex,omitempty"`
	ConditionalCompile *ConditionalSection `json:"conditional_compilation,omitempty"`
	Folders            []CodeFolder        `json:"folders,omitempty"`
	EditorTabs         []EditorTab         `json:"editor_tabs,omitempty"`
	ClassPublicities   []ClassPublicity    `json:"class_publicities,omitempty"`
	EventIndices       []EventIndex        `json:"event_indices,omitempty"`
	EPackageFiles      []string            `json:"epackage_files,omitempty"`
	Losable            *LosableSection     `json:"losable,omitempty"`

	// Warnings records non-fatal problems: unknown sections, sections that
	// could not be decoded, or trailing bytes in a decoded section.
	Warnings []string `json:"warnings,omitempty"`

	// rawSections keeps payloads by section key for debugging and for a future
	// writer. It is intentionally not serialized.
	rawSections map[uint32][]byte
	// names caches the id -> name mapping of the project.
	names *nameMaps
}

// SystemInfo is the parsed 系统信息段.
type SystemInfo struct {
	ESystemVersion        string `json:"e_system_version"`
	ESystemMajor          int    `json:"e_system_major"`
	ESystemMinor          int    `json:"e_system_minor"`
	Language              int    `json:"language"`
	LanguageName          string `json:"language_name"`
	EProjectFormatVersion string `json:"e_project_format_version"`
	FormatMajor           int    `json:"format_major"`
	FormatMinor           int    `json:"format_minor"`
	FileType              int    `json:"file_type"`
	FileTypeName          string `json:"file_type_name"`
	ProjectType           int    `json:"project_type"`
	// IsSource is true for a *.e source project and false for a *.ec module.
	IsSource bool `json:"is_source"`
	IsModule bool `json:"is_module"`
}

// ProjectConfig is the parsed 用户信息段.
type ProjectConfig struct {
	Name                    string `json:"name"`
	Description             string `json:"description"`
	Author                  string `json:"author"`
	ZipCode                 string `json:"zip_code"`
	Address                 string `json:"address"`
	TelephoneNumber         string `json:"telephone_number"`
	FaxNumber               string `json:"fax_number"`
	Email                   string `json:"email"`
	Homepage                string `json:"homepage"`
	Copyright               string `json:"copyright"`
	Version                 string `json:"version"`
	WriteVersion            bool   `json:"write_version"`
	CompilePlugins          string `json:"compile_plugins"`
	ExportPublicClassMethod bool   `json:"export_public_class_method"`
}

// ResourceSection is the parsed 程序资源段: forms (窗口) and constants
// (常量 / 图片 / 声音).
type ResourceSection struct {
	Forms     []Form     `json:"forms,omitempty"`
	Constants []Constant `json:"constants,omitempty"`
}

// Form is one window (窗口) of the project.
type Form struct {
	Id         int    `json:"id"`
	IdHex      string `json:"id_hex"`
	MemoryAddr int32  `json:"memory_address"`
	Class      int    `json:"class"` // 窗口程序集 Id
	ClassHex   string `json:"class_hex,omitempty"`
	Name       string `json:"name"`
	Comment    string `json:"comment"`
	// UnknownBeforeClass preserves a header field that the reference
	// implementation does not name yet.
	UnknownBeforeClass int32         `json:"unknown_before_class,omitempty"`
	Elements           []FormElement `json:"elements,omitempty"`
}

// FormElement is a control (组件) or menu (菜单) of a form. Menus use
// DataType == 65539 and have Kind == "菜单".
type FormElement struct {
	Id       int    `json:"id"`
	IdHex    string `json:"id_hex"`
	DataType int    `json:"data_type"`
	Kind     string `json:"kind"`

	Name    string `json:"name"`
	Comment string `json:"comment"`

	// Control geometry.
	Left   int32 `json:"left,omitempty"`
	Top    int32 `json:"top,omitempty"`
	Width  int32 `json:"width,omitempty"`
	Height int32 `json:"height,omitempty"`
	Parent int   `json:"parent,omitempty"`
	// Children are element ids.
	Children []int `json:"children,omitempty"`

	Visible  bool  `json:"visible"`
	Disable  bool  `json:"disable"`
	TabStop  bool  `json:"tab_stop,omitempty"`
	Locked   bool  `json:"locked,omitempty"`
	TabIndex int32 `json:"tab_index,omitempty"`

	// Events maps an event index to a method id. For *.ec files this is the
	// event handler table; *.e files usually store it in EventIndices instead.
	Events []EventBinding `json:"events,omitempty"`

	// CWndAddress is the designer's last CWnd pointer. It has no meaning for
	// parsing and is kept for completeness.
	CWndAddress int32 `json:"cwnd_address,omitempty"`

	// ExtensionData is widget-specific configuration (blob).
	ExtensionData     []byte `json:"-"`
	ExtensionDataSize int    `json:"extension_data_size,omitempty"`

	// Menu-only fields.
	HotKey     int32  `json:"hot_key,omitempty"`
	Level      int32  `json:"level,omitempty"`
	Selected   bool   `json:"selected,omitempty"`
	Text       string `json:"text,omitempty"`
	ClickEvent int    `json:"click_event,omitempty"`
}

// EventBinding binds an event index (or library event id) to a method id.
type EventBinding struct {
	Index    int `json:"index"`
	MethodID int `json:"method_id"`
}

// ConstantKind describes what a resource constant holds.
type ConstantKind string

const (
	ConstantNone   ConstantKind = "空"
	ConstantNumber ConstantKind = "数值"
	ConstantBool   ConstantKind = "逻辑"
	ConstantDate   ConstantKind = "日期"
	ConstantText   ConstantKind = "文本"
	ConstantImage  ConstantKind = "图片"
	ConstantSound  ConstantKind = "声音"
)

// Constant is a 常量, 图片 or 声音 resource. Images and sounds carry their raw
// file bytes in Bytes; text/number/bool/date constants carry scalar values.
type Constant struct {
	Id         int          `json:"id"`
	IdHex      string       `json:"id_hex"`
	Name       string       `json:"name"`
	Comment    string       `json:"comment"`
	Flags      int          `json:"flags"`
	Kind       ConstantKind `json:"kind"`
	Public     bool         `json:"public,omitempty"`
	Hidden     bool         `json:"hidden,omitempty"`
	Unexamined bool         `json:"unexamined,omitempty"`
	LongText   bool         `json:"long_text,omitempty"`

	// Scalar value, one of: nil, float64, bool, string (dates are formatted),
	// or []byte for image/sound data.
	Value any `json:"value,omitempty"`
	// Text is a convenience rendering of Value for text constants.
	Text  string `json:"text,omitempty"`
	Bytes []byte `json:"-"` // image/sound payload
	Size  int    `json:"size,omitempty"`
}

// ECDependency is one entry of the 易模块记录段 (referenced .ec modules).
type ECDependency struct {
	InfoVersion  int       `json:"info_version"`
	FileSize     int32     `json:"file_size"`
	FileModified time.Time `json:"file_modified"`
	ReExport     bool      `json:"re_export,omitempty"`
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	DefinedIds   []IDRange `json:"defined_ids,omitempty"`
}

// IDRange is a run of [Start, Start+Count) ids defined by a referenced module.
type IDRange struct {
	Start int `json:"start"`
	Count int `json:"count"`
}

// CodeSection is the parsed 程序段.
type CodeSection struct {
	AllocatedIDNum int `json:"allocated_id_num"`
	Flag           int `json:"flag"`
	// MainMethod is the "_启动子程序" method id for module (.ec) files without
	// editor information; 0 otherwise.
	MainMethod             int          `json:"main_method,omitempty"`
	Libraries              []LibraryRef `json:"libraries,omitempty"`
	Classes                []ClassInfo  `json:"classes,omitempty"`
	Methods                []MethodInfo `json:"methods,omitempty"`
	GlobalVariables        []Variable   `json:"global_variables,omitempty"`
	Structs                []StructInfo `json:"structs,omitempty"`
	DllDeclares            []DllDeclare `json:"dll_declares,omitempty"`
	IconData               []byte       `json:"-"`
	IconSize               int          `json:"icon_size,omitempty"`
	DebugCommandParameters string       `json:"debug_command_parameters,omitempty"`
}

// LibraryRef is one support library (支持库) referenced by the project.
type LibraryRef struct {
	Index            int    `json:"index"`
	FileName         string `json:"file_name"`
	GUID             string `json:"guid"`
	Version          string `json:"version"`
	Name             string `json:"name"`
	MinRequiredCmd   int    `json:"min_required_cmd,omitempty"`
	MinRequiredType  int    `json:"min_required_data_type,omitempty"`
	MinRequiredConst int    `json:"min_required_constant,omitempty"`
}

// ClassInfo is one 程序集 (a static class) or window/class module.
type ClassInfo struct {
	Id         int    `json:"id"`
	IdHex      string `json:"id_hex"`
	MemoryAddr int32  `json:"memory_address"`
	// Form is the associated window id for a window class (窗口程序集).
	Form      int    `json:"form,omitempty"`
	BaseClass int    `json:"base_class,omitempty"`
	Name      string `json:"name"`
	Comment   string `json:"comment"`
	// Methods holds method ids; resolve them against CodeSection.Methods.
	Methods   []int      `json:"method_ids,omitempty"`
	Variables []Variable `json:"variables,omitempty"`
}

// MethodInfo is one 子程序.
type MethodInfo struct {
	Id         int    `json:"id"`
	IdHex      string `json:"id_hex"`
	MemoryAddr int32  `json:"memory_address"`
	// Class is the owning 程序集 id; 0 for a free method.
	Class          int            `json:"class,omitempty"`
	ClassHex       string         `json:"class_hex,omitempty"`
	Flags          int            `json:"flags"`
	Public         bool           `json:"public,omitempty"`
	Hidden         bool           `json:"hidden,omitempty"`
	ReturnDataType int            `json:"return_data_type"`
	ReturnTypeName string         `json:"return_type_name,omitempty"`
	Name           string         `json:"name"`
	Comment        string         `json:"comment"`
	Variables      []Variable     `json:"variables,omitempty"`
	Parameters     []Variable     `json:"parameters,omitempty"`
	CodeData       MethodCodeData `json:"code_data"`
	// CodeParsed reports whether the method body was decoded into a statement
	// tree (even if it renders to an empty string, e.g. module stubs).
	CodeParsed bool `json:"code_parsed,omitempty"`
	// CodeText is the statement tree rendered as 易语言-like source code.
	CodeText string `json:"code_text,omitempty"`
	// ParseError explains why CodeText is empty for a malformed method.
	ParseError string `json:"parse_error,omitempty"`
	// Code is the parsed statement tree (*codedata.StatementBlock). It is not
	// serialized; the UI may use CodeText instead.
	Code any `json:"-"`
}

// MethodCodeData holds the six byte blobs that make up a method body.
type MethodCodeData struct {
	LineOffset            []byte `json:"-"`
	BlockOffset           []byte `json:"-"`
	MethodReference       []byte `json:"-"`
	VariableReference     []byte `json:"-"`
	ConstantReference     []byte `json:"-"`
	ExpressionData        []byte `json:"-"`
	LineOffsetSize        int    `json:"line_offset_size"`
	BlockOffsetSize       int    `json:"block_offset_size"`
	MethodReferenceSize   int    `json:"method_reference_size"`
	VariableReferenceSize int    `json:"variable_reference_size"`
	ConstantReferenceSize int    `json:"constant_reference_size"`
	ExpressionDataSize    int    `json:"expression_data_size"`
}

// Variable is a local/parameter/global/class/struct/DLL parameter variable.
// Type is one of "local", "parameter", "global", "class", "struct", "dll".
type Variable struct {
	Id       int    `json:"id"`
	IdHex    string `json:"id_hex"`
	Type     string `json:"type"`
	DataType int    `json:"data_type"`
	TypeName string `json:"type_name,omitempty"`
	Flags    int    `json:"flags"`
	Name     string `json:"name"`
	Comment  string `json:"comment"`
	UBound   []int  `json:"ubound,omitempty"`

	// Flag helpers, filled while parsing.
	Public   bool `json:"public,omitempty"`
	Hidden   bool `json:"hidden,omitempty"`
	Static   bool `json:"static,omitempty"`
	ByRef    bool `json:"by_ref,omitempty"`
	Array    bool `json:"array,omitempty"`
	Optional bool `json:"optional,omitempty"`
}

// StructInfo is one 数据类型 (user-defined structure).
type StructInfo struct {
	Id         int        `json:"id"`
	IdHex      string     `json:"id_hex"`
	MemoryAddr int32      `json:"memory_address"`
	Flags      int        `json:"flags"`
	Public     bool       `json:"public,omitempty"`
	Hidden     bool       `json:"hidden,omitempty"`
	Name       string     `json:"name"`
	Comment    string     `json:"comment"`
	Members    []Variable `json:"members,omitempty"`
}

// DllDeclare is one DLL命令.
type DllDeclare struct {
	Id             int        `json:"id"`
	IdHex          string     `json:"id_hex"`
	MemoryAddr     int32      `json:"memory_address"`
	Flags          int        `json:"flags"`
	Public         bool       `json:"public,omitempty"`
	Hidden         bool       `json:"hidden,omitempty"`
	ReturnDataType int        `json:"return_data_type"`
	ReturnTypeName string     `json:"return_type_name,omitempty"`
	Name           string     `json:"name"`
	Comment        string     `json:"comment"`
	LibraryName    string     `json:"library_name"`
	EntryPoint     string     `json:"entry_point"`
	Parameters     []Variable `json:"parameters,omitempty"`
}

// InitECSection is the parsed 初始模块段.
type InitECSection struct {
	ECNames     []string `json:"ec_names,omitempty"`
	InitMethods []int    `json:"init_methods,omitempty"`
}

// ConfigExSection is the parsed 辅助信息段3.
type ConfigExSection struct {
	ExternalFilePaths []string `json:"external_file_paths,omitempty"`
	ECPassword        string   `json:"ec_password,omitempty"`
	ECPasswordTips    string   `json:"ec_password_tips,omitempty"`
}

// ConditionalSection is the parsed 编译条件信息段.
type ConditionalSection struct {
	ActivatedScheme int                 `json:"activated_scheme"`
	Schemes         []CompilationScheme `json:"schemes,omitempty"`
}

// CompilationScheme is one name/features pair of the conditional compilation
// section.
type CompilationScheme struct {
	Name     string `json:"name"`
	Features string `json:"features"`
}

// CodeFolder is one folder of the editor's code tree (编辑过滤器信息段).
type CodeFolder struct {
	Key       int    `json:"key"`
	ParentKey int    `json:"parent_key"`
	Name      string `json:"name"`
	Expand    bool   `json:"expand,omitempty"`
	Children  []int  `json:"children,omitempty"`
}

// EditorTab is one tab of the editor (编辑信息段2). Only the tab type and its
// raw payload are decoded; the layout of each tab type is editor metadata that
// this program does not need.
type EditorTab struct {
	TypeID   byte   `json:"type_id"`
	TypeName string `json:"type_name,omitempty"`
	Data     []byte `json:"-"`
	DataSize int    `json:"data_size"`
}

// ClassPublicity is one entry of 辅助信息段2.
type ClassPublicity struct {
	Class int `json:"class"`
	Flags int `json:"flags"`
}

// EventIndex is one entry of 辅助信息段1, mapping a form event to a method.
type EventIndex struct {
	FormID   int `json:"form_id"`
	UnitID   int `json:"unit_id"`
	EventID  int `json:"event_id"`
	MethodID int `json:"method_id"`
}

// LosableSection is the parsed 可丢失程序段. Only the removed-defined-item
// table is decoded; the reference implementation also marks this section as
// optional.
type LosableSection struct {
	OutFile            string              `json:"out_file"`
	RemovedDefinitions []RemovedDefinition `json:"removed_definitions,omitempty"`
}

// RemovedDefinition is one entry of the removed-defined-item table.
type RemovedDefinition struct {
	Id    int    `json:"id"`
	Name  string `json:"name"`
	Flags int    `json:"flags"`
}

// --- Convenience lookups -------------------------------------------------

// MethodByID returns the method with the given id, or nil.
func (d *Document) MethodByID(id int) *MethodInfo {
	if d == nil || d.Code == nil {
		return nil
	}
	for i := range d.Code.Methods {
		if d.Code.Methods[i].Id == id {
			return &d.Code.Methods[i]
		}
	}
	return nil
}

// ClassByID returns the class with the given id, or nil.
func (d *Document) ClassByID(id int) *ClassInfo {
	if d == nil || d.Code == nil {
		return nil
	}
	for i := range d.Code.Classes {
		if d.Code.Classes[i].Id == id {
			return &d.Code.Classes[i]
		}
	}
	return nil
}

// FormByID returns the form with the given id, or nil.
func (d *Document) FormByID(id int) *Form {
	if d == nil || d.Resource == nil {
		return nil
	}
	for i := range d.Resource.Forms {
		if d.Resource.Forms[i].Id == id {
			return &d.Resource.Forms[i]
		}
	}
	return nil
}

// ConstantByID returns the constant with the given id, or nil.
func (d *Document) ConstantByID(id int) *Constant {
	if d == nil || d.Resource == nil {
		return nil
	}
	for i := range d.Resource.Constants {
		if d.Resource.Constants[i].Id == id {
			return &d.Resource.Constants[i]
		}
	}
	return nil
}

// ClassMethods resolves a class's method ids to method values, skipping ids
// that do not exist.
func (d *Document) ClassMethods(c *ClassInfo) []*MethodInfo {
	var out []*MethodInfo
	for _, id := range c.Methods {
		if m := d.MethodByID(id); m != nil {
			out = append(out, m)
		}
	}
	return out
}

// Images returns the image resource constants.
func (r *ResourceSection) Images() []Constant {
	var out []Constant
	for _, c := range r.Constants {
		if c.Kind == ConstantImage {
			out = append(out, c)
		}
	}
	return out
}

// Sounds returns the sound resource constants.
func (r *ResourceSection) Sounds() []Constant {
	var out []Constant
	for _, c := range r.Constants {
		if c.Kind == ConstantSound {
			out = append(out, c)
		}
	}
	return out
}

// TextConstants returns the non-resource constants.
func (r *ResourceSection) TextConstants() []Constant {
	var out []Constant
	for _, c := range r.Constants {
		if c.Kind != ConstantImage && c.Kind != ConstantSound {
			out = append(out, c)
		}
	}
	return out
}
