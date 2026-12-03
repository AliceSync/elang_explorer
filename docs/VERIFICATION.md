# dns.e 解析独立验证报告

本文档记录 `elang-explorer` 对 `testdata/dns.e`（用户提供的易语言源码工程，纯数据文件）的
独立验证方法、结果、结构摘要以及已知限制。

- 验证日期：2026-12-02
- 参考文件：`testdata/dns.e`
  - 大小：935,489 字节
  - SHA-256：`aea4778876a2aeed5b16a77c17394ea09a3c6f27df18af727021f51d569f9514`
- 结论：**PASS**。两套互相独立的实现（Python 参考解析器 / Go 解析器）对 dns.e 的段表、
  程序信息、窗口与控件、常量、程序段声明、模块依赖等全部一致；Go 单元测试全绿。

## 1. 验证方法

验证采用“双实现交叉比对”的方式，**不修改解析器实现**：

| 角色 | 实现 | 位置 | 说明 |
| --- | --- | --- | --- |
| 独立参考实现 | Python 3 从零实现 | `verify/reference.py` | 仅依据 C# 公共领域参考实现 `QIQI.EProjectFile`（`OpenEpl/EProjectFile 源码（本地只读副本）`，只读）编写，不复用 Go 代码 |
| 参考期望数据 | JSON | `verify/expected.json` | 由 Python 参考解析生成，约 3.2 MB |
| 被测实现 | Go | `internal/epl`、`cmd/elang-dump` | 本仓库解析器，`go run ./cmd/elang-dump testdata/dns.e` 输出 JSON |
| 比对脚本 | Python 3 | `verify/check.py` | 把 Go JSON 与 expected.json 逐项对比，输出 PASS/FAIL |
| Go 侧断言 | Go test | `internal/epl/verify_test.go` | 硬编码独立参考数值 + 截断/损坏输入鲁棒性测试 |

Python 参考实现覆盖的 C# 源码逻辑：

- `ProjectFileReader.cs`：`CNWTEPRG` 魔数、100 字节段头、`0x15117319` 段头魔数、段名 XOR 解码；
- `Sections/ESystemInfoSection.cs`、`ProjectConfigSection.cs`、`ResourceSection.cs`、
  `CodeSection.cs`、`ECDependenciesSection.cs`、`InitECSection.cs`、`LosableSection.cs`、
  `EPackageInfoSection.cs`、`FolderSection.cs`、`ClassPublicitySection.cs`、
  `EventIndicesSection.cs`、`ProjectConfigExSection.cs`、`ConditionalCompilationSection.cs`、
  `EditorInfoSection.cs`、`EndOfFileSection.cs`；
- `Internal/ExtensionMethod.cs`：`ReadStringWithLengthPrefix`、`ReadCStyleString`、
  `ReadBStr`、`ReadBytesWithLengthPrefix`、`ReadMfcStyleCountPrefix`、
  `ReadBlocksWithIdAndOffest`、`ReadBlocksWithIdAndMemoryAddress`；
- `FormInfo.cs` / `FormControlInfo.cs` / `FormMenuInfo.cs` / `ConstantInfo.cs` /
  `ClassInfo.cs` / `MethodInfo.cs` / `StructInfo.cs` / `DllDeclareInfo.cs` /
  `VariableInfo/*.cs` / `ECDependencyInfo.cs` / `EplSystemId.cs`。

说明：Python 参考实现只解析到“方法声明 + 六个代码字节流的大小/摘要”，不解析字节码
（字节码渲染由独立的 Go 包 `internal/codedata` 负责，其正确性不在本报告“双实现交叉比对”
的范围内，只由 Go 侧测试与人工抽查样本验证）。

## 2. 复现命令

```bash
cd elang-explorer
source /etc/profile.d/go.sh

# 1) 生成参考期望数据（Python 3.12，仅读取 dns.e）
python3 verify/reference.py testdata/dns.e
# -> verify/expected.json，同时打印：11 sections, 1 form, 184 constants,
#    41 classes, 1779 methods, 6 globals, 20 structs, 559 DLL declares, 1 dependency

# 2) 运行 Go 解析器并与参考数据比对（68845 项）
python3 verify/check.py
# 或复用已有 Go dump：
go run ./cmd/elang-dump testdata/dns.e > /tmp/dns.json
python3 verify/check.py --go-json /tmp/dns.json

# 3) Go 侧独立断言 + 鲁棒性测试
go test ./internal/epl -run 'TestVerify' -v
go test ./...

# 4) 查看 Go 解析结果
go run ./cmd/elang-dump testdata/dns.e > /tmp/dns.json    # 约 3 MB
```

`verify/check.py` 本次运行结果：

```text
=== 独立验证：Python 参考实现 vs Go 解析器 ===
输入文件 : testdata/dns.e
SHA-256  : aea4778876a2aeed5b16a77c17394ea09a3c6f27df18af727021f51d569f9514
参考实现 : verify/reference.py -> verify/expected.json
Go 输出  : go run ./cmd/elang-dump
比较项   : 68845
子程序代码文本 : 7 个渲染出文本, 0 个 ParseError, 1772 个为 19 字节空占位

RESULT: PASS
```

`go test ./...` 本次结果：`elang-explorer`、`cmd/elang-dump` 无测试文件；
`internal/app`、`internal/codedata`、`internal/epl` 全部 `ok`。

## 3. dns.e 结构摘要

以下数值全部由 Python 参考实现独立测得，并与 Go 实现逐项比对一致。

### 3.1 段表（11 段）

| # | Key | 段名 | Optional | 数据长度 | 段头偏移 | 数据偏移 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `0x02007319` | 系统信息段 | 否 | 60 | 8 | 108 |
| 2 | `0x01007319` | 用户信息段 | 是 | 156 | 168 | 268 |
| 3 | `0x04007319` | 程序资源段 | 否 | 249387 | 424 | 524 |
| 4 | `0x03007319` | 程序段 | 否 | 684100 | 249911 | 250011 |
| 5 | `0x08007319` | 初始模块段 | 否 | 6 | 934111 | 934211 |
| 6 | `0x0C007319` | 易模块记录段 | 否 | 136 | 934217 | 934317 |
| 7 | `0x0B007319` | 辅助信息段2 | 是 | 320 | 934453 | 934553 |
| 8 | `0x05007319` | 可丢失程序段 | 是 | 61 | 934873 | 934973 |
| 9 | `0x09007319` | 编辑信息段2 | 是 | 59 | 935034 | 935134 |
| 10 | `0x0A007319` | 辅助信息段1 | 是 | 96 | 935193 | 935293 |
| 11 | `0x07007319` | （结束段，名称为空） | 否 | 0 | 935389 | 935489 |

段表首尾相接、正好覆盖整个文件（最后一个字节位于 935489），文件末尾无 trailing 数据。
每段 `InfoChecksum` / `DataChecksum` 也被两个实现读取并逐字节比对一致；其校验算法本身
未在参考实现中公开，因此本项目只比对数值、不校验算法。

### 3.2 程序信息

- 系统信息段：易语言版本 4.0，格式版本 1.6，语言 1（简体中文 GBK），FileType 1（源码工程 `.e`）。
- 用户信息段：
  - 程序名称：`dns快速替换器`
  - 作者：`乐乐`
  - 备注/说明：`dns快速替换器\r\n@备注:\r\ndns快速替换器`
  - 版权：`随便写的 没版权`
  - 版本：`1.0.1.0`
  - 编译插件、公开类方法等其余字段为空/否。

### 3.3 程序资源段

**窗口（1 个）**

| 窗口 Id | 名称 | 注释 | 关联窗口程序集 |
| --- | --- | --- | --- |
| `0x52010001` | `_启动窗口` | 在程序启动后自动调入本窗口 | `0x1901000A`（窗口程序集_启动窗口） |

**控件（10 个，无菜单）**

| # | Id | 名称 | DataType | 扩展数据大小 |
| --- | --- | --- | --- | --- |
| 1 | `0x06010000` | （窗口本身，空名称） | 65537 | 109 |
| 2 | `0x1601000C` | `dns114` | 131074 | 51 |
| 3 | `0x16010009` | `谷歌dns` | 131074 | 52 |
| 4 | `0x16010008` | `阿里dns` | 131074 | 52 |
| 5 | `0x16010007` | `百度dns` | 131074 | 52 |
| 6 | `0x16010006` | `修改` | 131074 | 49 |
| 7 | `0x16010005` | `主用dns` | 131086 | 87 |
| 8 | `0x16010004` | `状态` | 131075 | 123 |
| 9 | `0x16010003` | `备用dns` | 131086 | 87 |
| 10 | `0x16010002` | `皮肤` | 131073 | 209513（皮肤二进制数据） |

**常量（184 个）**

| 类型 | 数量 |
| --- | --- |
| 数值常量（value type 23） | 87 |
| 文本常量（value type 26） | 97 |
| 图片常量 | 0 |
| 声音常量 | 0 |

### 3.4 程序段声明

| 项目 | 数量 |
| --- | --- |
| 程序集（Class） | 41 |
| 子程序（Method） | 1779 |
| 全局变量 | 6 |
| 数据类型（结构体） | 20 |
| DLL 命令 | 559 |
| 支持库 | 3 |

- `AllocatedIdNum = 72820`，`Flag = 0`，`MainMethod = 0`，图标数据 136,606 字节，
  程序段末尾 40 字节保留区（与 C# 写入器一致）。
- 41 个程序集：`窗口程序集_启动窗口`、`普通填表`、`外部树型框`、`外部控件操作`、
  `文件`、`类_系统服务`……`__HIDDEN_TEMP_MOD__`（完整清单见 expected.json
  `summary.class_names`）。所有程序集引用的子程序 Id 均能在子程序表中解析（missing = 0）。
- 6 个全局变量：`百度状态`、`状态114`、`谷歌状态`、`阿里状态`（逻辑型）、
  `普通填表`、`内存`（类实例，公开）。
- 20 个数据类型：`客户信息`、`套接字地址`、`精易_磁盘信息`、`项目数据`、
  `线程许可证`、`列表框信息`、`精易_模块信息`、`精易_进程信息`、`精易_进程结构`、
  `StartupInfo`、`精易_窗口信息`、`精易_进程信息列表`、`精易_坐标`、`精易_矩形`、
  `表项结构信息`、`精易_内存属性`、`OPENFILENAME`、`精易_时间`、`配置项数据`、`注册表_键`。
- 3 个支持库：

  | 文件 | 名称 | 版本 | GUID |
  | --- | --- | --- | --- |
  | `krnln` | 系统核心支持库 | 5.3 | `d09f2340818511d396f6aaf844c7e325` |
  | `exui` | EX_UI界面库 | 201408.30 | `{84A90340-1CE7-4C96-8FFC-FB0124DE9AD7}` |
  | `spec` | 特殊功能支持库 | 3.1 | `A512548E76954B6E92C21055517615B0` |

**子程序代码体（ExpressionData）**

- 1779/1779 个子程序均被 Go 解析器成功解析成语句树（`code_parsed == true`），
  `ParseError = 0`。
- 其中 7 个是真实事件处理子程序（ExpressionData 261～750 字节），渲染出非空代码文本：
  `__启动窗口_创建完毕`、`_百度dns_左键单击`、`_dns114_左键单击`、
  `_谷歌dns_左键单击`、`_阿里dns_左键单击`、`ping`、`_修改_左键单击`。
- 其余 1772 个是模块接口占位方法，ExpressionData 均为 19 字节空调用占位
  （`6a 00000000 ffff 00… 36 01`），解析成功但按参考实现渲染为空字符串；
  这是正常现象，不是解析失败。

### 3.5 易模块依赖

| 名称 | 路径 | InfoVersion | 文件大小 | DefinedIds 区段数 |
| --- | --- | --- | --- | --- |
| `精易模块` | `C:\Users\乐乐\Desktop\编辑器\精易模块.ec` | 2 | 2,015,603 | 6 |

文件修改时间（FILETIME 转换后）：`2014-11-01T15:26:55.628994Z`，`ReExport = false`。
只记录依赖关系，不读取、不加载、不执行 `精易模块.ec`。

### 3.6 其余段

- 初始模块段：`ECName = []`、`InitMethod = []`（空）。
- 辅助信息段2（类公开性）：40 条。
- 辅助信息段1（事件索引）：6 条；第一条 `method_id` 解析为 `__启动窗口_创建完毕`。
- 编辑信息段2：3 个标签页（type_id 5 / 3 / 1，data_size 8 / 13 / 19）。
- 可丢失程序段：`OutFile = C:\Users\乐乐\Desktop\dns.exe`，无删除项；
  末尾 20 字节保留数据 `00000000…ffffffff`（解析为未知尾部，不参与结构）。
- 无 编辑过滤器信息段、辅助信息段3、编译条件信息段、易包信息段1、易模块记录段2。

## 4. 与 C# 参考实现的一致性

1. **段容器**：魔数、段头 100 字节布局、`0x15117319` 段头魔数、段名 XOR
   （`(i+1)%4` 轮转 key 小端字节，结束段除外）、GBK 解码、结束段判定与 C#
   `ProjectFileReader` 完全一致。Python 与 Go 各自独立实现，段表 11 段的
   key/name/optional/index/length/offset/checksum 全部一致。
2. **字符串原语**：长度前缀字符串、C 风格字符串、BSTR、MFC 风格计数、
   定长字符串（遇 NUL 截断）均按 `ExtensionMethod.cs` 实现。
3. **块数组布局**：`BlocksWithIDAndOffset`（count + byteSize + ids + offsets +
   带自身长度前缀的元素体，元素位置 = 数组结束后 start + offsets[i]）用于
   方法局部变量/参数、全局变量、结构体成员、DLL 参数、常量、窗口控件/菜单；
   `BlocksWithIDAndMemoryAddress`（headerSize = count*8 + ids + memoryAddresses +
   顺序元素体）用于程序集、子程序、结构体、DLL 命令、窗口。二者在 dns.e 上
   与两个实现逐字节一致。
4. **声明字段**：Class/Method/Struct/DLL/变量/常量/窗口/控件的字段顺序、Flags
   和数组布局与 C# 各 `Read*` 方法一致（含方法体六个带长度前缀的代码字节流）。
5. **程序段末尾 40 字节、资源段末尾 4 字节、系统信息段末尾 32 字节**：均为 C#
   写入器写入的保留/填充字节，读取端按参考实现行为跳过；Go 侧对“程序段末尾
   非 40 字节”会记录 warning，dns.e 无 warning。
6. **结束段**：无 payload，名称为空（不参与 XOR）；C# `EndOfFileSection` 要求
   data 长度为 0。Go 侧约定不对结束段标记 `Parsed`，Python 参考数据中该段
   `parsed=true`（状态标记差异，非数据差异），`check.py` 已按约定跳过该字段比较。

## 5. Go 侧鲁棒性测试（`internal/epl/verify_test.go`）

测试与 Go 解析器同包，独立断言值全部来自 Python 参考实现（不复制 Go 解析逻辑）。
覆盖：

- 段表逐字段断言（11 段 key/name/optional/index/checksum/offset/length）；
- 所有段被消费：段头/数据首尾相接、每段 data_offset = offset+100、最后一段结束
  正好等于文件大小、无 trailing 数据、非结束段全部 `Parsed`、`Warnings` 为空；
- 程序名/作者/版权/版本、窗口与 10 个控件、184 常量（87 数值 + 97 文本）、
  41 程序集/1779 子程序/6 全局变量/20 数据类型/559 DLL/3 支持库/1 依赖模块；
- 名称解析：程序集、子程序、事件索引、依赖模块；
- 方法体：1779 个 `MethodInfo.Code != nil`；7 个真实处理子程序 CodeText 非空
  （与独立参考的 7 个名称集合完全一致），1772 个 19 字节空占位不得渲染出文本，
  dns.e 不允许出现 ParseError；
- 截断输入：对文件开头、每个段头/数据边界 ±1 字节、1/8…7/8 位置共 **66** 个前缀
  逐一解析，必须返回 error 且不得 panic；
- 损坏输入：文件魔数/段头魔数损坏、段长度溢出、结束段 key 被篡改 → 必须报错；
  未知段 key、首段长度置 0 → 允许“报错或带 warning 容错”，但不得 panic；
  另对 16 个分散字节做单字节翻转、6 种退化输入（nil/空/"CNWTEPRG"/截断头/垃圾）
  断言绝不 panic；
- 最小合法工程（魔数 + 空结束段）可解析且段表被完全消费。

运行结果：

```text
$ go test ./internal/epl -run 'TestVerify' -v
--- PASS: TestVerifySectionTable
--- PASS: TestVerifyAllSectionsConsumed
--- PASS: TestVerifyProgramInfo
--- PASS: TestVerifyStructureCounts
--- PASS: TestVerifyNames
--- PASS: TestVerifyMethodBodies
    verify_test.go: 已解码 1779/1779 个子程序；其中 7 个渲染出代码文本:
    [__启动窗口_创建完毕 _百度dns_左键单击 _dns114_左键单击 _谷歌dns_左键单击
     _阿里dns_左键单击 ping _修改_左键单击]；1772 个为 19 字节空占位
--- PASS: TestVerifyTruncatedInputs
--- PASS: TestVerifyCorruptedInputs
--- PASS: TestVerifyMinimalProject
PASS
```

## 6. CodeText 渲染质量抽查

`verify/check.py` 校验的是“是否解析/是否应渲染”，代码文本内容本身未被逐字验证
（C# 参考实现不 passthrough 渲染文本，无法自动交叉比对）。人工抽查 7 个非空样本，
语句结构、缩进、中文关键字（`.如果真`、`.如果真结束`）、字符串/注释/常量的呈现
与易语言源码语义一致。示例（`__启动窗口_创建完毕`，节选）：

```text
特殊功能支持库::_Cmd4 (系统_取网络主DNS后缀 ())
状态.EX_UI界面库::_Type2_Member8 = “开始初始化...”
.如果真 (ping () == 0)
    状态.EX_UI界面库::_Type2_Member8 = “初始化完毕！” + 百度状态 + 状态114 + 谷歌状态 + 阿里状态
.如果真结束
```

`ping`（节选）：

```text
.如果真 (系统核心支持库::_Cmd435 (“180.76.76.76”, 1000) == -1)
    百度dns.EX_UI界面库::_Type1_Member15 = 真
    百度状态 = “无法与百度dns通信”
.如果真结束
```

## 6.1 代码字节码渲染的独立交叉验证（审查补充）

方法声明以外的**语句/表达式字节码**另外做了一轮独立比对：

- 审查者另写了一个 Python 3 oracle，逐行移植 C# 的 `CodeDataParser.cs` 与各 `Statements/Expressions.ToTextCode`（不执行任何易语言内容），从 dns.e 程序段独立提取全部 1779 个子程序；
- 1779 个方法全部解析成功（`code_parsed=true`、`ParseError=0`）：7 个真实处理程序有非空代码文本，1772 个是 19 字节空调用占位（解析为 1 条空语句、渲染为空串）；
- 表达式节点清单逐项一致：`call=50, member=11, var=19, str=50, num=23, const=20, bool=16, default=2`；运算符 `+ : 11, == : 6, = : 12`；库常量 `(lib=0,id=0): 20`；
- 7 个非空方法的完整渲染文本与 Python oracle **逐字符一致**，并作为 golden 断言写入 `internal/codedata/review_test.go`；该文件另含手工构造的全操作码样本、字段顺序、优先级/括号、错误与截断用例，共 75 个子测试。

审查发现并修复了 4 个真实缺陷（均在 `internal/codedata`，修复后已回归）：

1. `0x23` 枚举常量字节流第一个 int16 是 **StructID**、第二个是 **LibraryID**（原先写反）；
2. 数字字面量需按 C# `double.ToString()` 语义输出（`1000000` 而不是 `1e+06`）；
3. `0x38` 变量分支需要把 `parseMember` 置真（否则“数组下标的成员访问”会挂到数组上）；
4. 日期字面量判断时间格式时要包含纳秒（`TimeOfDay.TotalSeconds == 0`）。

另按审查建议增加了递归深度上限（2048，防栈溢出）并把 `ParseStatementBlock` 的所有 panic 统一转为 error。

### 6.2 IDE 风格源码视图

`Document.SourceText()` 把同一份解析结果展开为易语言文本代码（`.版本/.程序集/.子程序/.参数/.局部变量/.数据类型/.DLL命令/.常量`），
Go 测试断言：`.子程序` 行数 = 1779、`.DLL命令` = 559、`.数据类型` = 20、`.常量` = 184，且包含窗口程序集与真实处理程序代码
（`internal/epl/core_test.go: TestCoreSourceText`）。桌面端的语法高亮/只读编辑器只影响显示，不参与本报告的交叉验证。

## 7. 已知限制

1. **不加载 `.fne` 支持库**：解析器不读取/不加载任何 Windows 二进制支持库，因此
   支持库命令名、类型名、常量名使用稳定占位符（`系统核心支持库::_Cmd435`、
   `#系统核心支持库::_Const0`、`EX_UI界面库::_Type2_Member8` 等）；数据库命令/常量
   的**文本名称**未还原，但 ID 与引用关系正确。
2. **1772 个子程序为空代码占位**：dns.e 中模块接口方法的 ExpressionData 是 19 字节
   空调用占位，解析成功但渲染为空文本，属数据本身特性，不是解析缺陷。
3. **字节码渲染已做独立 oracle 比对**（见 §6.1），但 Python oracle 只按 C# 参考实现
   复现，未与真实易语言 IDE 的输出比对；渲染风格以 C# 参考为准，可能与 IDE 有细节差异。
4. **常量资源路径覆盖有限**：dns.e 不含图片/声音常量（0/0），其解析分支只做了代码
   审查与格式对照，未被真实数据覆盖。
5. **加密 `.e` 不支持**：`WTLE` 加密工程（含密码提示的 EC）不在支持范围；解析器对
   此类文件返回明确错误。`CryptEC` 分支同样未实现。
6. **校验和算法未验证**：段头 `InfoChecksum` / `DataChecksum` 只做两实现数值比对，
   参考实现未公开算法，项目不校验校验和。
7. **保留字节**：系统信息段末尾 32 字节、资源段末尾 4 字节、程序段末尾 40 字节等
   写入器填充按参考实现跳过；Go 会记录非预期尾部 warning，但 dns.e 无 warning。
8. **未知段容错**：未知 key 的数据段按参考实现作为原始数据保留并记录 warning，
   不算解析错误（与 C# `GeneralSection` 行为一致）。
9. **UI 未做真实窗口测试**：本机为无显示环境，桌面 GUI 只验证了 `go vet`/`go build`
   与 headless dump；真实窗口交互未测试。
10. **编辑信息段2 只解码类型与长度**：各标签页内部布局未解析（参考实现的
    EditorTabInfo 子类型未移植），不影响结构浏览。

## 8. 交付物与写入范围

本次验证新增/修改的文件（均在本任务的写权限范围内）：

| 文件 | 说明 |
| --- | --- |
| `verify/reference.py` | 独立的 Python 3 参考解析器（只读 dns.e，输出 expected.json） |
| `verify/expected.json` | Python 参考解析结果（3.2 MB，包含完整声明结构） |
| `verify/check.py` | Go `--dump-json` 与参考数据的逐项比对脚本 |
| `internal/epl/verify_test.go` | Go 侧独立断言与截断/损坏输入鲁棒性测试 |
| `docs/VERIFICATION.md` | 本报告 |

本报告范围内的交叉验证未修改解析器实现；其后根据 §6.1 的审查结论，Lead 在
`internal/codedata` 修复了 4 个字节码渲染缺陷并补充了鲁棒性加固（不影响本报告其余结论）。
安全边界：全程只读取 `testdata/dns.e` 这一纯数据文件；未下载、未运行、未解包任何
易语言 exe/dll/fne/ec 文件；参考 C# 源码只读。
