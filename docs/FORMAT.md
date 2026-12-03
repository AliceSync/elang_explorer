# 易语言 `.e` / `.ec` 文件格式分析

本文记录本项目（Go 只读解析器）对易语言工程文件格式的研究结果。结论来源：

1. 公开领域 C# 参考实现 [OpenEpl/EProjectFile](https://github.com/OpenEpl/EProjectFile)（阅读源码，未运行其二进制）；
2. 对用户提供的 `testdata/dns.e`（935,489 字节）逐字节验证；
3. 独立 Python 参考实现 `verify/reference.py` 交叉核对（见 `docs/VERIFICATION.md`）。

所有整数均为 **little-endian**。字符串默认按工程声明的字符集解码（`Language=1` → GBK，`2` → ASCII，`3` → Big5，`4` → Shift-JIS）。

## 1. 总体布局

```
+----------------+  8 bytes
| "CNWTEPRG"     |            魔数（CNWT EPRG）
+----------------+
| Section 0      |  100 字节段头 + DataLength 字节数据
+----------------+
| Section 1      |
+----------------+
| ...            |
+----------------+
| End section    |  Key = 0x07007319，DataLength = 0
+----------------+
```

文件 = 8 字节魔数 + 若干数据段，最后一段固定为“结束段”。段可以按任意顺序出现（`dns.e` 中系统信息段在用户信息段之前），解析器必须按 Key 分派而不是按顺序猜测。

加密工程以 `WTLE`（`57 54 4C 45`）开头，紧跟一个加密类型字段（`1` = 标准加密 EStd，`0x00020001` = EC 加密），本项目的只读解析器暂不处理。

## 2. 段头（100 字节）

| 偏移 | 长度 | 类型 | 含义 |
|---:|---:|---|---|
| 0x00 | 4 | int32 | 固定 `0x15117319`（段头魔数） |
| 0x04 | 4 | int32 | InfoCheckSum（信息校验和，本项目不校验，仅保留） |
| 0x08 | 4 | uint32 | **Section Key**（段类型标识，见下表） |
| 0x0C | 30 | bytes | 段名（XOR 混淆，见 §2.1），NUL 截断 |
| 0x2A | 2 | int16 | 对齐填充 |
| 0x2C | 4 | int32 | Index（段序号，从 1 开始） |
| 0x30 | 4 | int32 | IsOptional（0/1；未知段是否允许跳过） |
| 0x34 | 4 | int32 | DataCheckSum（数据校验和，仅保留） |
| 0x38 | 4 | int32 | **DataLength**（后面数据字节数） |
| 0x3C | 40 | bytes | 保留（通常全 0） |
| 0x64 | DataLength | bytes | 段数据 |

### 2.1 段名编码

段名是 30 字节缓冲，按 Key 的小端 4 字节做循环 XOR（结束段 `0x07007319` 除外，其段名为空）：

```
keyBytes = little_endian_uint32(key)
for i in 0..len(name):
    name[i] ^= keyBytes[(i + 1) % 4]
name = gbk_decode(name.split(b'\0')[0])
```

例：`key=0x02007319` 的段名解码为 `系统信息段`；`0x03007319` → `程序段`。

## 3. 段类型（Key）

| Key | 段名 | 本项目 |
|---|---|---|
| `0x01007319` | 用户信息段 | ✅ 程序名称/作者/备注/版本/版权等 |
| `0x02007319` | 系统信息段 | ✅ 易版本、编码、格式版本、FileType、ProjectType |
| `0x03007319` | 程序段 | ✅ 程序集/子程序/变量/数据类型/DLL/支持库/图标/字节码 |
| `0x04007319` | 程序资源段 | ✅ 窗口/控件/菜单/常量/图片/声音 |
| `0x05007319` | 可丢失程序段 | ✅ OutFile + 已删除定义表（原始数据保留） |
| `0x06007319` | 未知旧段 | 原始保留 |
| `0x07007319` | 结束段 | ✅ 解析结束标记，数据必须为空 |
| `0x08007319` | 初始模块段 | ✅ 初始模块名 + 初始化方法 ID |
| `0x09007319` | 编辑信息段2 | ✅ 标签页类型概览（每页原始数据保留） |
| `0x0A007319` | 辅助信息段1 | ✅ 窗口事件→方法索引表 |
| `0x0B007319` | 辅助信息段2 | ✅ 程序集公开性 |
| `0x0C007319` | 易模块记录段 | ✅ 依赖的 .ec 列表 |
| `0x0D007319` | 易包信息段1 | ✅ 易包文件名列表 |
| `0x0E007319` | 编辑过滤器信息段 | ✅ 代码树文件夹 |
| `0x0F007319` | 易模块记录段2 | 加密模块密码记录，原始保留 |
| `0x10007319` | 辅助信息段3 | ✅ 外部文件路径、EC 加密密码/提示 |
| `0x11007319` | 编译条件信息段 | ✅ 编译方案/特性 |

## 4. 基础二进制原语

参考实现中的“字符串/数组”原语（本项目 `internal/epl/reader.go` 一一对应）：

| 原语 | 布局 |
|---|---|
| 定长字符串 `fixedString(n)` | n 字节，遇 `0x00` 截断，按工程编码解码 |
| 长度前缀字符串 `stringWithLengthPrefix` | `int32 byteLen` + `byteLen` 字节（同样 NUL 截断） |
| C 字符串 `cString` | 字节序列直到 `0x00` |
| BSTR `bstr` | `int32 len`（**包含**结尾 `0x00`，`0` 表示空串）+ `len-1` 字节 + `0x00` |
| 字节集 `bytesWithLengthPrefix` | `int32 len` + `len` 字节 |
| 字节大小前缀的 int32 数组 | `int32 byteSize` + `byteSize/4` 个 int32 |
| 字节大小前缀的 int16 数组 | `int32 byteSize` + `byteSize/2` 个 int16 |
| MFC 风格计数 | `uint16 count`；若为 `0xFFFF` 则再读 `int32 count` |
| MFC 计数 + 长度前缀字符串数组 | 先计数，再逐个 length-prefixed 字符串 |

### 4.1 两种“块表”

**(A) BlocksWithIDAndOffset**（用于方法内变量、常量表、窗口元素、已删除定义表）

```
int32 count
int32 byteSize                      # 从 id 数组开始到数据结束的总字节数
int32 ids[count]
int32 offsets[count]                # 相对“数组之后”的起点
start = 当前偏移（数组之后）
元素 i 位于 start + offsets[i]：
    int32 elementSize
    byte  payload[elementSize]
```

**(B) BlocksWithIDAndMemoryAddress**（用于程序集、子程序、数据类型、DLL、窗口）

```
int32 headerSize                    # = count * 8
int32 ids[count]
int32 memoryAddresses[count]
然后 count 个元素体按顺序排列（无长度前缀，长度由解析器按结构读取）
```

## 5. 系统信息段（`0x02007319`）

| 字段 | 类型 | 说明 |
|---|---|---|
| ESystemVersion | int16 major, int16 minor | 易语言版本，如 4.0 |
| Unknown | int32 | 固定 1 |
| Language | int32 | 1=GBK，2=ASCII，3=Big5，4=Shift-JIS |
| EProjectFormatVersion | int16 major, int16 minor | 工程格式版本，如 1.6 |
| FileType | int32 | 1=源码 `.e`，3=模块 `.ec` |
| Unknown | int32 | 0 |
| ProjectType | int32 | 工程类型（0 等） |
| Reserved | 32 bytes | 全 0 |

## 6. 用户信息段（`0x01007319`）

依次为 10 个 length-prefixed 字符串：程序名称、备注、作者、邮编、地址、电话、传真、邮箱、主页、版权；随后版本号 4×int32、`WriteVersion`（0=true 的反向标志）、20 字节定长“编译插件”、`ExportPublicClassMethod`、未知 int32。

`dns.e` 中：名称 `dns快速替换器`，备注含 `@备注:` 与“随便写的 没版权”，作者 `乐乐`，版本 `1.0.1.0`。

## 7. 程序资源段（`0x04007319`）

```
Forms:     BlockWithIDAndMemoryAddress
Constants: BlockWithIDAndOffset
```

### 7.1 窗口（Form）

每个元素体：`int32 unknownBeforeClass`、`int32 Class`（窗口程序集 ID）、`name`、`comment`、`Elements`（块表 A）。

### 7.2 控件与菜单（FormElement）

元素体开头是 `int32 DataType`；`DataType == 65539 (0x10003)` 表示菜单，否则为控件。

控件：

```
20 bytes unknown（一般全 0）
name: cString
comment: cString
CWndAddress: int32
Left, Top, Width, Height: int32
unknownBeforeParent: int32
Parent: int32
Children: int32 count + int32[count]     # id 列表
Cursor: bytesWithLengthPrefix
Tag: cString
unknownBeforeVisible: int32
showStatus: int32                         # bit0 可见, bit1 禁用, bit2 TabStop, bit4 锁定
TabIndex: int32
Events: int32 count + (int32 eventIndex, int32 methodId)[count]
20 bytes unknown（一般全 0）
ExtensionData: 剩余字节（控件私有数据，如皮肤）
```

菜单：

```
20 bytes unknown
name: cString
comment: cString（占位，菜单不使用）
HotKey: int32
Level: int32
showStatus: int32          # bit0=隐藏, bit1=禁用, bit2=选中
Text: cString
ClickEvent: int32
剩余字节（通常 16 字节）
```

### 7.3 常量/图片/声音

块表 A；每个元素：

```
int16 Flags           # bit0 未验证, bit1 公开, bit2 隐藏, bit4 长文本
name: cString
comment: cString
然后按 Id 的高 4 位分派：
  (id >> 28) == 1  常量：byte valueType
       22 = 空
       23 = double
       24 = 逻辑（int32 != 0）
       25 = 日期（OLE Automation double）
       26 = 文本（BSTR）
  (id >> 28) == 2  图片：bytesWithLengthPrefix
  (id >> 28) == 3  声音：bytesWithLengthPrefix
```

ID 高位对应 `0x18000000`(常量)、`0x28000000`(图片)、`0x38000000`(声音)。

## 8. 程序段（`0x03007319`）

```
int32 AllocatedIdNum
int32 unknown (51113791 = 0x0300003F)
int32sWithByteSizePrefix  MinRequiredCommands[]      # 每个支持库一项
int16sWithByteSizePrefix  MinRequiredDataTypes[]
int16sWithByteSizePrefix  MinRequiredConstants[]
Libraries: MFC count + 每项一个 length-prefixed 字符串
           "文件名\rGUID\rmajor\rminor\r库名"
int32 Flag              # bit0: 图标前有 16 字节未知数据
int32 MainMethod        # 仅无编辑信息的 .ec：_启动子程序 的方法 ID
[16 bytes unknown if Flag&1]
IconData: bytesWithLengthPrefix
DebugCommandParameters: stringWithLengthPrefix
Classes:        BlockWithIDAndMemoryAddress
Methods:        BlockWithIDAndMemoryAddress
GlobalVariables:BlockWithIDAndOffset
Structs:        BlockWithIDAndMemoryAddress
DllDeclares:    BlockWithIDAndMemoryAddress
40 bytes reserved
```

### 8.1 ID 类型

ID = 32 位：高 8 位是类型，低 24 位是编号。

| 类型 Tag | 含义 |
|---|---|
| `0x04000000` | 子程序 |
| `0x05000000` | 全局变量 |
| `0x09000000` | 普通程序集 |
| `0x0A000000` | DLL 命令 |
| `0x15000000` | 程序集变量 / 类成员 |
| `0x18000000` | 常量 |
| `0x19000000` | 窗口程序集 |
| `0x25000000` | 局部变量 / 参数 |
| `0x28000000` | 图片资源 |
| `0x35000000` | 数据类型成员 |
| `0x38000000` | 声音资源 |
| `0x41000000` | 数据类型 |
| `0x45000000` | DLL 参数 |
| `0x49000000` | 类模块 |
| `0x52000000` | 窗口 |
| `0x06000000` | 窗口自身（This） |
| `0x16000000` | 窗口控件 |
| `0x26000000` | 窗口菜单 |

### 8.2 程序集（ClassInfo）

`Form`(int32，关联窗口)、`BaseClass`(int32)、`name`、`comment`、`Methods`（int32 byteSize + int32[byteSize/4] 方法 ID）、`Variables`（变量表 A）。

### 8.3 子程序（MethodInfo）

```
Class: int32             # 所属程序集 ID
Flags: int32             # bit3 公开, bit7 隐藏
ReturnDataType: int32    # 内置类型 tag 或用户类型 ID
name: stringWithLengthPrefix
comment: stringWithLengthPrefix
LocalVariables: 变量表 A
Parameters:     变量表 A
LineOffset:        bytesWithLengthPrefix
BlockOffset:       bytesWithLengthPrefix
MethodReference:   bytesWithLengthPrefix
VariableReference: bytesWithLengthPrefix
ConstantReference: bytesWithLengthPrefix
ExpressionData:    bytesWithLengthPrefix   # 语句/表达式字节码
```

### 8.4 变量表（块表 A 元素体）

```
DataType: int32
Flags: int16
UBound: byte count + int32[count]      # 数组各维上界；空数组 = 非数组
name: cString
comment: cString
```

Flags 依变量种类解释：全局 `0x100` 公开 / `0x200` 隐藏；局部 `0x1` 静态；参数 `0x2` 参考 / `0x4` 可空 / `0x8` 数组；数据类型成员 `0x2` 传址；DLL 参数 `0x2` 传址 / `0x8` 数组。

### 8.5 数据类型 / DLL 命令

- 数据类型：`Flags`、`name`、`comment`、成员变量表 A（成员 ID tag `0x35000000`）。
- DLL 命令：`Flags`、`ReturnDataType`、`name`、`comment`、`LibraryName`、`EntryPoint`、参数变量表 A（参数 ID tag `0x45000000`）。

## 9. 语句/表达式字节码（ExpressionData）

`ExpressionData` 是定长操作码流，控制流以“开始/结束”成对标记（类似结构化字节码），与 C# 参考实现的 `CodeDataParser.cs` 一致：

| 操作码 | 含义 |
|---|---|
| `0x50` | 否则（If 的 else 分支结束） |
| `0x51` | 如果结束 |
| `0x52` | 如果真结束 |
| `0x53` | 判断某 Case 结束 |
| `0x54` | 判断结束 |
| `0x55` | 循环体结束标记 |
| `0x6A` | 常规调用语句 |
| `0x6B` | 如果（两分支） |
| `0x6C` | 如果真 |
| `0x6D` | 判断开始（后跟 0x6E） |
| `0x6E` | 判断某 Case 开始 |
| `0x6F` | 默认 |
| `0x70` | 循环开始（循环首调用） |
| `0x71` | 循环结束（循环尾调用） |

表达式/字面量操作码：`0x17` double、`0x18` 逻辑、`0x19` 日期、`0x1A` BSTR 文本、`0x1B` 常量 ID、`0x1C` 库常量、`0x1E` 子程序指针、`0x21` 调用（后跟方法 ID、库 ID、flag、未检查代码 BSTR、注释 BSTR、参数表）、`0x23` 枚举常量、`0x38` 变量/This、`0x39` 访问成员、`0x3A` 访问数组、`0x3B` int32 数值、`0x1F/0x20` 数组字面量、`0x01` 参数表结束、`0x37` 结束标记。

## 10. 易模块记录段（`0x0C007319`）

```
int32 count
repeat count:
    int32 InfoVersion (1 或 2)
    int32 FileSize
    int64 FileLastModified   # Windows FILETIME（100ns since 1601-01-01 UTC）
    [如果 InfoVersion >= 2] int32 ReExport(0/1)
    name: stringWithLengthPrefix
    path: stringWithLengthPrefix
    int32sWithByteSizePrefix starts[]
    int32sWithByteSizePrefix counts[]
```

`dns.e` 中依赖 1 个“精易模块”，路径 `C:\Users\乐乐\Desktop\编辑器\精易模块.ec`。

## 11. 其它可选段

- **初始模块段**：MFC 计数字符串数组 + int32 字节大小的初始化方法 ID 数组。
- **辅助信息段1**：每 16 字节一组 `(FormID, UnitID, EventID, MethodID)`。
- **辅助信息段2**：每 8 字节一组 `(ClassID, Flags)`。
- **编辑过滤器信息段**：`int32 allocatedKey`，随后循环 `(int32 expand, int32 key, int32 parentKey, name, int32 byteSize + int32[childKeys])`。
- **可丢失程序段**：`OutFile` 字符串 + 已删除定义块表（`count, byteSize, ids[], nameCodes[], offsets[]`，名称在 `start+offset` 处为 C 字符串）。
- **辅助信息段3**：外部文件路径数组、EC 密码、密码提示。
- **编译条件信息段**：`int32 ActivatedScheme` + 方案名数组 + 特性数组。
- **编辑信息段2**：`int32 count-1` + 每页 `bytesWithLengthPrefix`，首字节是页类型（1 程序集 / 2 数据类型 / 3 全局变量 / 4 DLL 命令 / 5 窗口设计器 / 6 常量 / 7 图片 / 8 声音）。

## 12. 校验和字段

段头里的 `InfoCheckSum`、`DataCheckSum` 在公开资料中**没有可靠算法**（易语言内部使用），本项目只原样保留、不校验，也不影响解析。独立验证时用“段遍历正好耗尽文件、无 trailing 字节、ID 引用全部可解析”等结构性不变量代替校验和验证。

## 13. 参考

- [OpenEpl/EProjectFile](https://github.com/OpenEpl/EProjectFile)（公共领域）：本分析的主要格式依据。
- [OpenEpl/TextECode](https://github.com/OpenEpl/TextECode)：易语言二进制与文本代码互转。
- Hexacorn, *PE files and the Easy Programming Language (EPL)*：`.e` 魔数与资源概况。
- 古黑论《易语言源码文件格式分析报告》：段头标志 `0x19731115`、段地址与基本字符串格式的最早公开描述之一。
