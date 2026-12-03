package epl

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// ProjectMagic is the 8-byte ASCII magic at the start of every .e / .ec file.
const ProjectMagic = "CNWTEPRG"

// sectionHeaderMagic is the int32 little-endian marker at the start of every
// section header: 0x15117319.
const sectionHeaderMagic = 0x15117319

// Section keys. The key both identifies the section and encodes its name.
const (
	SectionProjectConfig      uint32 = 0x01007319 // 用户信息段
	SectionSystemInfo         uint32 = 0x02007319 // 系统信息段
	SectionCode               uint32 = 0x03007319 // 程序段
	SectionResource           uint32 = 0x04007319 // 程序资源段
	SectionLosable            uint32 = 0x05007319 // 可丢失程序段
	SectionUnknown06          uint32 = 0x06007319 // 已废弃
	SectionEndOfFile          uint32 = 0x07007319 // 结束段
	SectionInitEC             uint32 = 0x08007319 // 初始模块段
	SectionEditorInfo         uint32 = 0x09007319 // 编辑信息段2
	SectionEventIndices       uint32 = 0x0A007319 // 辅助信息段1
	SectionClassPublicity     uint32 = 0x0B007319 // 辅助信息段2
	SectionECDependencies     uint32 = 0x0C007319 // 易模块记录段
	SectionEPackageInfo       uint32 = 0x0D007319 // 易包信息段1
	SectionFolder             uint32 = 0x0E007319 // 编辑过滤器信息段
	SectionEncryptedECRecord  uint32 = 0x0F007319 // 易模块记录段2（加密模块密码）
	SectionProjectConfigEx    uint32 = 0x10007319 // 辅助信息段3
	SectionConditionalCompile uint32 = 0x11007319 // 编译条件信息段
)

// sectionNames maps known keys to their human readable Chinese names.
var sectionNames = map[uint32]string{
	SectionProjectConfig:      "用户信息段",
	SectionSystemInfo:         "系统信息段",
	SectionCode:               "程序段",
	SectionResource:           "程序资源段",
	SectionLosable:            "可丢失程序段",
	SectionUnknown06:          "未知段(0x06)",
	SectionEndOfFile:          "结束段",
	SectionInitEC:             "初始模块段",
	SectionEditorInfo:         "编辑信息段2",
	SectionEventIndices:       "辅助信息段1",
	SectionClassPublicity:     "辅助信息段2",
	SectionECDependencies:     "易模块记录段",
	SectionEPackageInfo:       "易包信息段1",
	SectionFolder:             "编辑过滤器信息段",
	SectionEncryptedECRecord:  "易模块记录段2(加密)",
	SectionProjectConfigEx:    "辅助信息段3",
	SectionConditionalCompile: "编译条件信息段",
}

// SectionKeyName returns the Chinese name of a known section key, describing
// unknown keys by number.
func SectionKeyName(key uint32) string {
	if n, ok := sectionNames[key]; ok {
		return n
	}
	return fmt.Sprintf("未知段(0x%08X)", key)
}

// SectionInfo describes one section header of a project file.
type SectionInfo struct {
	Key          uint32 `json:"key"`
	KeyHex       string `json:"key_hex"`
	Name         string `json:"name"`
	Optional     bool   `json:"optional"`
	Index        int32  `json:"index"`
	Offset       int64  `json:"offset"`      // file offset of the section header
	DataOffset   int64  `json:"data_offset"` // file offset of the section data
	DataLength   int    `json:"data_length"`
	InfoChecksum uint32 `json:"info_checksum"`
	DataChecksum uint32 `json:"data_checksum"`
	ReservedPad  int16  `json:"reserved_pad"`
	// Parsed reports whether this implementation decoded the section payload.
	Parsed bool `json:"parsed"`
	// DataHexPrefix is the first few bytes of the payload, useful when the
	// section is unknown or failed to parse.
	DataHexPrefix string `json:"data_hex_prefix,omitempty"`
	// Data is the raw payload. It is not included in JSON output.
	Data []byte `json:"-"`
}

// rawSection is the internal representation produced by scanSections.
type rawSection struct {
	info SectionInfo
	data []byte
}

// decodeSectionName decodes the 30-byte obfuscated section name. Every byte is
// XORed with the key bytes rotated by one, except for the end-of-file section.
func decodeSectionName(key uint32, encoded []byte) string {
	buf := make([]byte, len(encoded))
	copy(buf, encoded)
	if key != SectionEndOfFile {
		var keyBytes [4]byte
		binary.LittleEndian.PutUint32(keyBytes[:], key)
		for i := range buf {
			buf[i] ^= keyBytes[(i+1)%4]
		}
	}
	return DefaultCharset.Decode(cutAtNUL(buf))
}

// scanSections walks the section table of a project file. It reads every
// section header up to and including the end-of-file section (0x07007319).
func scanSections(data []byte) ([]rawSection, error) {
	if len(data) < len(ProjectMagic) || string(data[:len(ProjectMagic)]) != ProjectMagic {
		const wtleMagic = 0x454C5457 // "WTLE" little-endian: encrypted project
		if len(data) >= 8 && binary.LittleEndian.Uint32(data) == wtleMagic {
			return nil, fmt.Errorf("加密的易语言工程文件暂不支持（文件头 WTLE，需要密码解密）")
		}
		return nil, fmt.Errorf("不是易语言工程文件：缺少魔数 %q", ProjectMagic)
	}
	var sections []rawSection
	off := len(ProjectMagic)
	for {
		if off+100 > len(data) {
			return nil, fmt.Errorf("truncated section header at offset 0x%X", off)
		}
		r := newReader(data[off:], DefaultCharset)
		r.where = fmt.Sprintf("section header at 0x%X", off)
		if magic := r.u32(); magic != sectionHeaderMagic {
			return nil, fmt.Errorf("bad section magic 0x%08X at offset 0x%X", magic, off)
		}
		info := SectionInfo{Offset: int64(off)}
		info.InfoChecksum = r.u32()
		info.Key = r.u32()
		nameBytes := r.bytes(30)
		info.ReservedPad = r.i16()
		info.Index = r.i32()
		info.Optional = r.i32() != 0
		info.DataChecksum = r.u32()
		length := r.i32()
		r.skip(40)
		if length < 0 || off+100+int(length) > len(data) {
			return nil, fmt.Errorf("section 0x%08X declares invalid data length %d at offset 0x%X", info.Key, length, off)
		}
		info.Name = decodeSectionName(info.Key, nameBytes)
		if info.Name == "" && info.Key != SectionEndOfFile {
			info.Name = SectionKeyName(info.Key)
		}
		info.KeyHex = fmt.Sprintf("0x%08X", info.Key)
		info.DataLength = int(length)
		info.DataOffset = int64(off + 100)
		info.Data = data[off+100 : off+100+int(length)]
		prefix := len(info.Data)
		if prefix > 32 {
			prefix = 32
		}
		info.DataHexPrefix = hexString(info.Data[:prefix])
		sections = append(sections, rawSection{info: info, data: info.Data})
		off += 100 + int(length)
		if info.Key == SectionEndOfFile {
			return sections, nil
		}
		if off >= len(data) {
			return nil, fmt.Errorf("project file ends before the end-of-file section")
		}
	}
}

func hexString(b []byte) string {
	const digits = "0123456789abcdef"
	var sb strings.Builder
	sb.Grow(len(b) * 2)
	for _, c := range b {
		sb.WriteByte(digits[c>>4])
		sb.WriteByte(digits[c&0xF])
	}
	return sb.String()
}
