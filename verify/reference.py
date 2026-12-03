#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Independent minimal reference parser for 易语言 (EPL) project files (*.e).

This module is a from-scratch Python 3 reimplementation of the *decoding* part of
the public-domain C# reference implementation:

    OpenEpl/EProjectFile  (QIQI.EProjectFile)

It is intentionally written without reading or reusing the Go parser in this
repository (internal/epl), so that the two implementations can be compared as
genuinely independent witnesses of the on-disk format.

Scope (enough to verify the Go parser against dns.e):
  * the section table (magic "CNWTEPRG" + 100-byte section headers)
  * 系统信息段 (system info)          key 0x02007319
  * 用户信息段 (project config)       key 0x01007319
  * 程序资源段 (forms + constants)     key 0x04007319
  * 程序段 (declarations only)        key 0x03007319
      - classes / methods / global variables / structs / DLL declarations
      - method bodies are only measured, not parsed (bytecode parsing is out of
        scope for this reference parser)
  * 易模块记录段 (EC dependencies)     key 0x0C007319
  * 初始模块段 (initial EC modules)    key 0x08007319
  * 可丢失程序段 (losable section)     key 0x05007319
  * 易包信息段1 (EPackage info)        key 0x0D007319
  * 辅助 sections that are trivial to decode (folders, class publicity, event
    indices, config ex, conditional compilation, editor tabs)

Safety: this program only *reads* the bytes of a local file.  It never runs,
loads, unpacks or otherwise executes any 易语言 binary or module.  Run it only on
the supplied pure-data test file:

    python3 verify/reference.py testdata/dns.e

Output: JSON on stdout (use --output to write a file).  Exit code 0 on success,
1 on a malformed file, 2 on usage errors.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import struct
import sys
from datetime import datetime, timedelta, timezone

# --------------------------------------------------------------------------
# Format constants (from ProjectFileReader.cs / PredefinedSections.cs)
# --------------------------------------------------------------------------

MAGIC = b"CNWTEPRG"
SECTION_HEADER_MAGIC = 0x15117319
SECTION_HEADER_SIZE = 100  # 4+4+4+30+2+4+4+4+4+40

KEY_PROJECT_CONFIG = 0x01007319  # 用户信息段
KEY_SYSTEM_INFO = 0x02007319     # 系统信息段
KEY_CODE = 0x03007319            # 程序段
KEY_RESOURCE = 0x04007319        # 程序资源段
KEY_LOSABLE = 0x05007319         # 可丢失程序段
KEY_UNKNOWN_06 = 0x06007319      # deprecated
KEY_END_OF_FILE = 0x07007319     # 结束段
KEY_INIT_EC = 0x08007319         # 初始模块段
KEY_EDITOR_INFO = 0x09007319     # 编辑信息段2
KEY_EVENT_INDICES = 0x0A007319   # 辅助信息段1
KEY_CLASS_PUBLICITY = 0x0B007319 # 辅助信息段2
KEY_EC_DEPENDENCIES = 0x0C007319 # 易模块记录段
KEY_EPACKAGE_INFO = 0x0D007319   # 易包信息段1
KEY_FOLDER = 0x0E007319          # 编辑过滤器信息段
KEY_ENCRYPTED_EC_RECORD = 0x0F007319  # 易模块记录段2 (加密)
KEY_PROJECT_CONFIG_EX = 0x10007319    # 辅助信息段3
KEY_CONDITIONAL_COMPILE = 0x11007319  # 编译条件信息段

SECTION_KEY_NAMES = {
    KEY_PROJECT_CONFIG: "用户信息段",
    KEY_SYSTEM_INFO: "系统信息段",
    KEY_CODE: "程序段",
    KEY_RESOURCE: "程序资源段",
    KEY_LOSABLE: "可丢失程序段",
    KEY_UNKNOWN_06: "未知段(0x06)",
    KEY_END_OF_FILE: "结束段",
    KEY_INIT_EC: "初始模块段",
    KEY_EDITOR_INFO: "编辑信息段2",
    KEY_EVENT_INDICES: "辅助信息段1",
    KEY_CLASS_PUBLICITY: "辅助信息段2",
    KEY_EC_DEPENDENCIES: "易模块记录段",
    KEY_EPACKAGE_INFO: "易包信息段1",
    KEY_FOLDER: "编辑过滤器信息段",
    KEY_ENCRYPTED_EC_RECORD: "易模块记录段2(加密)",
    KEY_PROJECT_CONFIG_EX: "辅助信息段3",
    KEY_CONDITIONAL_COMPILE: "编译条件信息段",
}

# EplSystemId type bits (EplSystemId.cs)
ID_TYPE_CLASS = 0x49000000
ID_TYPE_FORM = 0x52000000
ID_TYPE_FORM_CLASS = 0x19000000
ID_TYPE_STATIC_CLASS = 0x09000000
ID_TYPE_METHOD = 0x04000000
ID_TYPE_GLOBAL = 0x05000000
ID_TYPE_STRUCT = 0x41000000
ID_TYPE_DLL = 0x0A000000

ID_MASK_TYPE = 0xFF000000
ID_MASK_NUM = 0x00FFFFFF

# FormElementInfo.DataType for menu entries.
DATA_TYPE_MENU = 65539

# ConstantInfo: the high nibble of the id selects 常量 / 图片 / 声音.
CONSTANT_ID_KIND = {1: "const", 2: "image", 3: "sound"}

ENCODINGS = {
    1: "gbk",
    2: "ascii",
    3: "big5",
    4: "sjis",
}

# --------------------------------------------------------------------------
# Errors and low-level reader
# --------------------------------------------------------------------------


class ParseError(Exception):
    """Raised when the file does not match the documented on-disk format."""


def hex32(value: int) -> str:
    return "0x%08X" % (value & 0xFFFFFFFF)


def type_of_id(item_id: int) -> int:
    return item_id & ID_MASK_TYPE


def decode(s: bytes, encoding: str) -> str:
    try:
        return s.decode(encoding)
    except (LookupError, UnicodeDecodeError):
        # Match C#/Go behaviour loosely: damaged strings must not abort parsing.
        return s.decode(encoding, errors="replace")


def cut_at_nul(b: bytes) -> bytes:
    i = b.find(b"\x00")
    return b if i < 0 else b[:i]


class Reader:
    """Bounds-checked little-endian cursor over one byte string."""

    def __init__(self, data: bytes, encoding: str = "gbk", label: str = ""):
        self.data = data
        self.pos = 0
        self.encoding = encoding
        self.label = label

    # -- positioning ------------------------------------------------------
    def remaining(self) -> int:
        return len(self.data) - self.pos

    def eof(self) -> bool:
        return self.pos >= len(self.data)

    def need(self, n: int) -> bytes:
        if n < 0:
            self.fail("negative length %d" % n)
        if self.pos + n > len(self.data):
            self.fail(
                "unexpected end of data: need %d byte(s) at offset %d, have %d"
                % (n, self.pos, len(self.data) - self.pos)
            )
        b = self.data[self.pos:self.pos + n]
        self.pos += n
        return b

    def skip(self, n: int) -> None:
        self.need(n)

    def fail(self, message: str) -> "NoReturn":  # type: ignore[name-defined]
        prefix = ("%s: " % self.label) if self.label else ""
        raise ParseError("%s%s (offset %d / 0x%X)"
                         % (prefix, message, self.pos, self.pos))

    # -- scalars ----------------------------------------------------------
    def u8(self) -> int:
        return self.need(1)[0]

    def u16(self) -> int:
        return struct.unpack("<H", self.need(2))[0]

    def i16(self) -> int:
        return struct.unpack("<h", self.need(2))[0]

    def u32(self) -> int:
        return struct.unpack("<I", self.need(4))[0]

    def i32(self) -> int:
        return struct.unpack("<i", self.need(4))[0]

    def i64(self) -> int:
        return struct.unpack("<q", self.need(8))[0]

    def f64(self) -> float:
        return struct.unpack("<d", self.need(8))[0]

    # -- strings ----------------------------------------------------------
    def fixed_string(self, n: int) -> str:
        return decode(cut_at_nul(self.need(n)), self.encoding)

    def string_with_length_prefix(self) -> str:
        n = self.i32()
        if n < 0:
            self.fail("negative string length %d" % n)
        return decode(cut_at_nul(self.need(n)), self.encoding)

    def c_string(self) -> str:
        start = self.pos
        while True:
            if self.pos >= len(self.data):
                self.fail("unterminated C string")
            if self.data[self.pos] == 0:
                s = decode(self.data[start:self.pos], self.encoding)
                self.pos += 1
                return s
            self.pos += 1

    def bstr(self):
        n = self.i32()
        if n < 0:
            self.fail("negative BSTR length %d" % n)
        if n == 0:
            return None
        b = self.need(n)
        # Last byte is the BSTR terminator (normally NUL).
        if b and b[-1] == 0:
            b = b[:-1]
        return decode(cut_at_nul(b), self.encoding)

    def bytes_with_length_prefix(self) -> bytes:
        n = self.i32()
        if n < 0:
            self.fail("negative byte array length %d" % n)
        return self.need(n)

    def mfc_count(self) -> int:
        n = self.u16()
        if n != 0xFFFF:
            return n
        v = self.i32()
        if v < 0:
            self.fail("negative MFC count %d" % v)
        return v

    def strings_with_mfc_count(self) -> list:
        n = self.mfc_count()
        return [self.string_with_length_prefix() for _ in range(n)]

    def int32s_fixed(self, n: int) -> list:
        if n < 0:
            self.fail("negative int32 count %d" % n)
        return [self.i32() for _ in range(n)]

    def int32s_with_byte_size_prefix(self) -> list:
        n = self.i32()
        if n < 0 or n % 4 != 0:
            self.fail("invalid int32 array byte size %d" % n)
        return self.int32s_fixed(n // 4)

    def int16s_with_byte_size_prefix(self) -> list:
        n = self.i32()
        if n < 0 or n % 2 != 0:
            self.fail("invalid int16 array byte size %d" % n)
        return [self.i16() for _ in range(n // 2)]

    # -- block arrays -----------------------------------------------------
    def blocks_with_id_and_offset(self, parse) -> list:
        """Compressed id/offset table (ExtensionMethod.ReadBlocksWithIdAndOffest)."""
        count = self.i32()
        byte_size = self.i32()
        if count < 0 or byte_size < 0:
            self.fail("invalid block array (count=%d, size=%d)" % (count, byte_size))
        end = self.pos + byte_size
        if end > len(self.data):
            self.fail("block array size %d overflows enclosing data" % byte_size)
        ids = self.int32s_fixed(count)
        offsets = self.int32s_fixed(count)
        start = self.pos
        out = []
        for item_id, offset in zip(ids, offsets):
            if offset < 0:
                self.fail("negative block offset %d" % offset)
            pos = start + offset
            if pos + 4 > end:
                self.fail("block offset %d out of range" % offset)
            saved = self.pos
            self.pos = pos
            length = self.i32()
            if length < 0 or self.pos + length > end:
                self.fail("block size %d out of range" % length)
            sub = Reader(self.data[self.pos:self.pos + length],
                         self.encoding, self.label)
            self.pos = self.pos + length
            out.append(parse(item_id, sub, length))
            # Element payloads normally follow each other in offset order, but
            # the table does not have to be sorted; restore the cursor so every
            # entry is read from its own offset below.
            self.pos = saved
        self.pos = end
        return out

    def blocks_with_id_and_memory_address(self, parse) -> list:
        """Uncompressed id/memory-address table (ExtensionMethod.ReadBlocksWithIdAndMemoryAddress)."""
        header_size = self.i32()
        if header_size < 0 or header_size % 8 != 0:
            self.fail("invalid block header size %d" % header_size)
        count = header_size // 8
        ids = self.int32s_fixed(count)
        addresses = self.int32s_fixed(count)
        return [parse(ids[i], addresses[i]) for i in range(count)]


# --------------------------------------------------------------------------
# Section header parsing
# --------------------------------------------------------------------------


def decode_section_name(key: int, raw: bytes) -> str:
    """Reproduce ProjectFileReader.DecodeName."""
    buf = bytearray(raw)
    if key != KEY_END_OF_FILE:
        key_bytes = struct.pack("<I", key & 0xFFFFFFFF)
        for i in range(len(buf)):
            buf[i] ^= key_bytes[(i + 1) % 4]
    return decode(cut_at_nul(bytes(buf)), "gbk")


def scan_sections(data: bytes) -> list:
    if len(data) < 8:
        raise ParseError("file is shorter than the 8-byte magic")
    if data[:8] != MAGIC:
        if len(data) >= 4:
            w = struct.unpack("<I", data[:4])[0]
            if w == 0x454C5457:  # "WTLE", encrypted project
                raise ParseError("encrypted 易语言 project files (WTLE) are out of scope")
        raise ParseError("not an 易语言 project file: missing magic CNWTEPRG")

    sections = []
    offset = len(MAGIC)
    while True:
        if offset + SECTION_HEADER_SIZE > len(data):
            raise ParseError("truncated section header at offset 0x%X" % offset)
        r = Reader(data[offset:offset + SECTION_HEADER_SIZE], "gbk",
                   "section header at 0x%X" % offset)
        magic = r.u32()
        if magic != SECTION_HEADER_MAGIC:
            raise ParseError("bad section magic 0x%08X at offset 0x%X"
                             % (magic, offset))
        info_checksum = r.u32()
        key = r.u32()
        raw_name = r.need(30)
        pad = r.i16()
        index = r.i32()
        optional = r.i32() != 0
        data_checksum = r.u32()
        data_length = r.i32()
        r.need(40)  # reserved
        if data_length < 0:
            raise ParseError("section %s declares negative data length %d"
                             % (hex32(key), data_length))
        data_start = offset + SECTION_HEADER_SIZE
        data_end = data_start + data_length
        if data_end > len(data):
            raise ParseError(
                "section %s data length %d overflows file at 0x%X"
                % (hex32(key), data_length, data_start))
        name = decode_section_name(key, raw_name)
        sections.append({
            "key": key & 0xFFFFFFFF,
            "key_hex": hex32(key),
            "name": name,
            "name_fallback": SECTION_KEY_NAMES.get(key & 0xFFFFFFFF, ""),
            "index": index,
            "optional": optional,
            "info_checksum": info_checksum,
            "data_checksum": data_checksum,
            "reserved_pad": pad,
            "offset": offset,
            "data_offset": data_start,
            "data_length": data_length,
            "data": data[data_start:data_end],
        })
        offset = data_end
        if (key & 0xFFFFFFFF) == KEY_END_OF_FILE:
            break
        if offset >= len(data):
            raise ParseError("file ends before the 结束段 (end-of-file section)")

    trailing = len(data) - offset
    return sections, trailing


# --------------------------------------------------------------------------
# Section payload decoders
# --------------------------------------------------------------------------


def parse_system_info(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "系统信息段")
    out = {}
    out["e_system_major"] = r.i16()
    out["e_system_minor"] = r.i16()
    out["unknown_after_version"] = r.i32()
    out["language"] = r.i32()
    out["format_major"] = r.i16()
    out["format_minor"] = r.i16()
    out["file_type"] = r.i32()
    out["unknown_before_project_type"] = r.i32()
    out["project_type"] = r.i32()
    out["e_system_version"] = "%d.%d" % (out["e_system_major"], out["e_system_minor"])
    out["e_project_format_version"] = "%d.%d" % (out["format_major"], out["format_minor"])
    out["language_name"] = {
        1: "简体中文 (GBK)", 2: "English (ASCII)",
        3: "繁體中文 (Big5)", 4: "日本語 (Shift-JIS)",
    }.get(out["language"], "未知")
    out["file_type_name"] = {1: "源码工程 (.e)", 3: "易模块 (.ec)"}.get(
        out["file_type"], "未知(%d)" % out["file_type"])
    out["is_source"] = out["file_type"] == 1
    out["is_module"] = out["file_type"] == 3
    # The C# writer appends 32 reserved bytes that its reader does not consume.
    out["trailing_bytes"] = r.remaining()
    out["section_encoding"] = ENCODINGS.get(out["language"], "gbk")
    return out


def parse_project_config(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "用户信息段")
    out = {}
    for field in ("name", "description", "author", "zip_code", "address",
                  "telephone_number", "fax_number", "email", "homepage",
                  "copyright"):
        out[field] = r.string_with_length_prefix()
    out["version"] = "%d.%d.%d.%d" % (r.i32(), r.i32(), r.i32(), r.i32())
    out["write_version"] = r.i32() == 0
    out["compile_plugins"] = r.fixed_string(20)
    out["export_public_class_method"] = r.i32() != 0
    out["unknown_after_export"] = r.i32()
    out["trailing_bytes"] = r.remaining()
    return out


def parse_form_element(item_id: int, r: Reader, length: int) -> dict:
    data_type = r.i32()
    elem = {
        "id": item_id,
        "id_hex": hex32(item_id),
        "data_type": data_type,
        "kind": "菜单" if data_type == DATA_TYPE_MENU else "控件",
    }
    if data_type == DATA_TYPE_MENU:
        elem.update(_parse_form_menu(r, item_id, length))
    else:
        elem.update(_parse_form_control(r, item_id, length))
    return elem


def _parse_form_menu(r: Reader, item_id: int, length: int) -> dict:
    start = r.pos
    elem = {}
    elem["unknown_before_name"] = r.need(20).hex()
    elem["name"] = r.c_string()
    elem["comment"] = r.c_string()  # menus have no comment field, must be empty
    elem["hot_key"] = r.i32()
    elem["level"] = r.i32()
    show_status = r.i32()
    elem["visible"] = (show_status & 0x1) == 0
    elem["disable"] = (show_status & 0x2) != 0
    elem["selected"] = (show_status & 0x4) != 0
    if show_status & 0xFFFFFFF8:
        r.fail("unknown menu show status flags 0x%08X" % show_status)
    elem["text"] = r.c_string()
    elem["click_event"] = r.i32()
    # The element length passed in already excludes the 4-byte data type.
    consumed = r.pos - start
    unknown = r.need(max(0, (length - 4) - consumed))
    elem["unknown_after_click_event"] = unknown.hex()
    return elem


def _parse_form_control(r: Reader, item_id: int, length: int) -> dict:
    start = r.pos
    elem = {}
    elem["unknown_before_name"] = r.need(20).hex()
    elem["name"] = r.c_string()
    elem["comment"] = r.c_string()
    elem["cwnd_address"] = r.i32()
    elem["left"] = r.i32()
    elem["top"] = r.i32()
    elem["width"] = r.i32()
    elem["height"] = r.i32()
    elem["unknown_before_parent"] = r.i32()
    elem["parent"] = r.i32()
    elem["children"] = r.int32s_with_byte_size_prefix()
    cursor = r.bytes_with_length_prefix()
    elem["cursor_size"] = len(cursor)
    elem["cursor_hex"] = cursor.hex() if len(cursor) <= 64 else cursor[:64].hex()
    elem["tag"] = r.c_string()
    elem["unknown_before_visible"] = r.i32()
    show_status = r.i32()
    elem["visible"] = (show_status & 0x1) != 0
    elem["disable"] = (show_status & 0x2) != 0
    elem["tab_stop"] = (show_status & 0x4) != 0
    elem["locked"] = (show_status & 0x10) != 0
    if show_status & 0xFFFFFFE8:
        r.fail("unknown control show status flags 0x%08X" % show_status)
    elem["tab_index"] = r.i32()
    event_count = r.i32()
    if event_count < 0:
        r.fail("negative event count %d" % event_count)
    elem["events"] = [{"index": r.i32(), "method_id": r.i32()}
                      for _ in range(event_count)]
    elem["unknown_before_extension_data"] = r.need(20).hex()
    consumed = r.pos - start
    ext_len = (length - 4) - consumed
    if ext_len < 0:
        r.fail("form control consumed %d bytes of a %d byte element"
               % (consumed, length - 4))
    elem["extension_data_size"] = ext_len
    r.need(ext_len)
    return elem


def parse_resource(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "程序资源段")

    def read_form(form_id, memory_address):
        return {
            "id": form_id,
            "id_hex": hex32(form_id),
            "memory_address": memory_address,
            "unknown_before_class": r.i32(),
            "class": r.i32(),
            "name": r.string_with_length_prefix(),
            "comment": r.string_with_length_prefix(),
            "elements": r.blocks_with_id_and_offset(parse_form_element),
        }

    forms = r.blocks_with_id_and_memory_address(read_form)
    for form in forms:
        form["class_hex"] = hex32(form["class"])

    def read_constant(constant_id, cr: Reader, length: int) -> dict:
        const = {
            "id": constant_id,
            "id_hex": hex32(constant_id),
            "kind": CONSTANT_ID_KIND.get((constant_id & 0xFFFFFFFF) >> 28, "unknown"),
            "flags": cr.i16(),
            "name": cr.c_string(),
            "comment": cr.c_string(),
        }
        if const["kind"] == "const":
            value_type = cr.u8()
            const["value_type"] = value_type
            if value_type == 22:
                const["value"] = None
            elif value_type == 23:
                const["value"] = cr.f64()
            elif value_type == 24:
                const["value"] = cr.i32() != 0
            elif value_type == 25:
                oa = cr.f64()
                # OLE Automation date: days since 1899-12-30.
                try:
                    dt = datetime(1899, 12, 30, tzinfo=timezone.utc) + timedelta(days=oa)
                    const["value"] = dt.isoformat()
                except (OverflowError, ValueError):
                    const["value"] = None
                const["oa_date"] = oa
            elif value_type == 26:
                const["value"] = cr.bstr()
            else:
                cr.fail("unknown constant value type %d" % value_type)
        elif const["kind"] == "image":
            b = cr.bytes_with_length_prefix()
            const["value_size"] = len(b)
            const["value_sha256"] = hashlib.sha256(b).hexdigest()
            const["value_magic"] = b[:16].hex()
        elif const["kind"] == "sound":
            b = cr.bytes_with_length_prefix()
            const["value_size"] = len(b)
            const["value_sha256"] = hashlib.sha256(b).hexdigest()
            const["value_magic"] = b[:16].hex()
        else:
            cr.fail("unexpected constant id type %s" % hex32(constant_id))
        const["trailing_bytes"] = cr.remaining()
        return const

    constants = r.blocks_with_id_and_offset(read_constant)
    return {
        "forms": forms,
        "constants": constants,
        "trailing_bytes": r.remaining(),
    }


def _read_variables(vr: Reader, kind: str) -> list:
    def read_var(item_id, sub: Reader, length: int) -> dict:
        var = {
            "id": item_id,
            "id_hex": hex32(item_id),
            "type": kind,
            "data_type": sub.i32(),
            "flags": sub.i16(),
        }
        ubound_count = sub.u8()
        var["ubound"] = sub.int32s_fixed(ubound_count)
        var["name"] = sub.c_string()
        var["comment"] = sub.c_string()
        var["trailing_bytes"] = sub.remaining()
        return var

    return vr.blocks_with_id_and_offset(read_var)


def parse_code(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "程序段")
    out = {
        "allocated_id_num": r.i32(),
        "marker": r.i32(),  # 51113791, checked by the C# writer only
    }
    out["min_required_cmds"] = r.int32s_with_byte_size_prefix()
    out["min_required_data_types"] = r.int16s_with_byte_size_prefix()
    out["min_required_constants"] = r.int16s_with_byte_size_prefix()
    libraries = []
    for entry in r.strings_with_mfc_count():
        parts = entry.split("\r")
        lib = {"raw": entry, "parts": parts}
        if len(parts) >= 5:
            lib.update({
                "file_name": parts[0],
                "guid": parts[1],
                "version": "%s.%s" % (parts[2], parts[3]),
                "name": parts[4],
            })
            try:
                lib["min_required_cmd"] = out["min_required_cmds"][len(libraries)]
            except IndexError:
                lib["min_required_cmd"] = 0
            try:
                lib["min_required_data_type"] = out["min_required_data_types"][len(libraries)]
            except IndexError:
                lib["min_required_data_type"] = 0
            try:
                lib["min_required_constant"] = out["min_required_constants"][len(libraries)]
            except IndexError:
                lib["min_required_constant"] = 0
        libraries.append(lib)
    out["libraries"] = libraries
    out["flag"] = r.i32()
    out["main_method"] = r.i32()
    if out["flag"] & 1:
        out["unknown_before_icon_data"] = r.need(16).hex()
    else:
        out["unknown_before_icon_data"] = None
    icon = r.bytes_with_length_prefix()
    out["icon_size"] = len(icon)
    out["icon_sha256"] = hashlib.sha256(icon).hexdigest() if icon else None
    out["debug_command_parameters"] = r.string_with_length_prefix()

    def read_class(class_id, memory_address):
        return {
            "id": class_id,
            "id_hex": hex32(class_id),
            "memory_address": memory_address,
            "form": r.i32(),
            "base_class": r.i32(),
            "name": r.string_with_length_prefix(),
            "comment": r.string_with_length_prefix(),
            "method_ids": r.int32s_fixed(r.i32() // 4),
            "variables": _read_variables(r, "class"),
        }

    def read_method(method_id, memory_address):
        method = {
            "id": method_id,
            "id_hex": hex32(method_id),
            "memory_address": memory_address,
            "class": r.i32(),
            "flags": r.i32(),
            "return_data_type": r.i32(),
            "name": r.string_with_length_prefix(),
            "comment": r.string_with_length_prefix(),
            "variables": _read_variables(r, "local"),
            "parameters": _read_variables(r, "parameter"),
            "code_data": {},
        }
        # The six code blobs are part of the method payload and must be
        # consumed here: blocks-with-memory-address payloads are sequential.
        for field, size_key in (
            ("line_offset", "line_offset_size"),
            ("block_offset", "block_offset_size"),
            ("method_reference", "method_reference_size"),
            ("variable_reference", "variable_reference_size"),
            ("constant_reference", "constant_reference_size"),
            ("expression_data", "expression_data_size"),
        ):
            blob = r.bytes_with_length_prefix()
            method["code_data"][size_key] = len(blob)
            if field == "expression_data":
                method["code_data"]["expression_data_sha256"] = (
                    hashlib.sha256(blob).hexdigest() if blob else None)
        return method

    def read_global(var_id, sub: Reader, length: int) -> dict:
        var = {
            "id": var_id,
            "id_hex": hex32(var_id),
            "type": "global",
            "data_type": sub.i32(),
            "flags": sub.i16(),
        }
        var["ubound"] = sub.int32s_fixed(sub.u8())
        var["name"] = sub.c_string()
        var["comment"] = sub.c_string()
        var["trailing_bytes"] = sub.remaining()
        return var

    def read_struct(struct_id, memory_address):
        return {
            "id": struct_id,
            "id_hex": hex32(struct_id),
            "memory_address": memory_address,
            "flags": r.i32(),
            "name": r.string_with_length_prefix(),
            "comment": r.string_with_length_prefix(),
            "members": _read_variables(r, "struct"),
        }

    def read_dll(dll_id, memory_address):
        return {
            "id": dll_id,
            "id_hex": hex32(dll_id),
            "memory_address": memory_address,
            "flags": r.i32(),
            "return_data_type": r.i32(),
            "name": r.string_with_length_prefix(),
            "comment": r.string_with_length_prefix(),
            "library_name": r.string_with_length_prefix(),
            "entry_point": r.string_with_length_prefix(),
            "parameters": _read_variables(r, "dll"),
        }

    out["classes"] = r.blocks_with_id_and_memory_address(read_class)
    out["methods"] = r.blocks_with_id_and_memory_address(read_method)
    out["global_variables"] = r.blocks_with_id_and_offset(read_global)
    out["structs"] = r.blocks_with_id_and_memory_address(read_struct)
    out["dll_declares"] = r.blocks_with_id_and_memory_address(read_dll)
    out["trailing_bytes"] = r.remaining()
    return out


def parse_ec_dependencies(data: bytes, encoding: str) -> list:
    r = Reader(data, encoding, "易模块记录段")
    count = r.i32()
    if count < 0:
        r.fail("negative EC dependency count %d" % count)
    deps = []
    for _ in range(count):
        dep = {
            "info_version": r.i32(),
            "file_size": r.i32(),
            "file_last_modified_filetime": r.i64(),
        }
        if dep["info_version"] > 2:
            r.fail("unsupported EC dependency info version %d" % dep["info_version"])
        if dep["file_last_modified_filetime"]:
            try:
                unix = (dep["file_last_modified_filetime"] - 116444736000000000) / 1e7
                dep["file_last_modified"] = datetime.fromtimestamp(
                    unix, tz=timezone.utc).isoformat()
            except (OverflowError, ValueError, OSError):
                dep["file_last_modified"] = None
        else:
            dep["file_last_modified"] = None
        if dep["info_version"] >= 2:
            dep["re_export"] = r.i32() != 0
        else:
            dep["re_export"] = False
        dep["name"] = r.string_with_length_prefix()
        dep["path"] = r.string_with_length_prefix()
        starts = r.int32s_with_byte_size_prefix()
        counts = r.int32s_with_byte_size_prefix()
        if len(starts) != len(counts):
            r.fail("defined id starts/counts length mismatch")
        dep["defined_ids"] = [{"start": s, "count": c}
                              for s, c in zip(starts, counts)]
        deps.append(dep)
    return deps


def parse_init_ec(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "初始模块段")
    names = r.strings_with_mfc_count()
    methods = r.int32s_with_byte_size_prefix()
    return {"ec_names": names, "init_methods": methods,
            "trailing_bytes": r.remaining()}


def parse_losable(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "可丢失程序段")
    out = {"out_file": r.string_with_length_prefix()}
    count = r.i32()
    size = r.i32()
    if count < 0 or size < 0:
        r.fail("invalid removed-defined-item table (count=%d, size=%d)"
               % (count, size))
    end = r.pos + size
    if end > len(r.data):
        r.fail("removed-defined-item table overflows section")
    ids = r.int32s_fixed(count)
    name_codes = r.int32s_fixed(count)
    offsets = r.int32s_fixed(count)
    start = r.pos
    items = []
    for i in range(count):
        r.pos = start + offsets[i]
        name = r.c_string()
        items.append({
            "id": ids[i],
            "id_hex": hex32(ids[i]),
            "name": name,
            "name_code": name_codes[i],
            "calculated_name_code": calculate_name_code(name, encoding),
        })
    r.pos = end
    out["removed_definitions"] = items
    out["unknown_tail"] = r.need(r.remaining()).hex()
    return out


def calculate_name_code(name: str, encoding: str):
    """Reproduce RemovedDefinedItemInfo.CalculateNameCode."""
    if not name:
        return 0x01000000
    b = name.encode(encoding, errors="replace")
    composition1 = (len(b) + 1) & 0xFF
    composition2 = 0
    for item in b:
        if 0x61 <= item <= 0x7A:  # 'a'..'z'
            composition2 = (composition2 - 0x20) & 0xFFFF
        composition2 = (composition2 + item) & 0xFFFF
    composition3 = b[0]
    return ((composition1 << 24) | (composition2 << 8) | composition3) & 0xFFFFFFFF


def parse_epackage_info(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "易包信息段1")
    names = []
    while not r.eof():
        name = r.string_with_length_prefix()
        names.append(None if name == "" else name)
    return {"file_names": names}


def parse_folder(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "编辑过滤器信息段")
    out = {"allocated_key": r.i32(), "folders": []}
    while not r.eof():
        expand = r.i32() != 0
        out["folders"].append({
            "expand": expand,
            "key": r.i32(),
            "parent_key": r.i32(),
            "name": r.string_with_length_prefix(),
            "children": r.int32s_fixed(r.i32() // 4),
        })
    return out


def parse_class_publicity(data: bytes, encoding: str) -> list:
    r = Reader(data, encoding, "辅助信息段2")
    if len(data) % 8 != 0:
        r.fail("class publicity section length %d is not a multiple of 8" % len(data))
    return [{"class": r.i32(), "flags": r.i32()} for _ in range(len(data) // 8)]


def parse_event_indices(data: bytes, encoding: str) -> list:
    r = Reader(data, encoding, "辅助信息段1")
    if len(data) % 16 != 0:
        r.fail("event index section length %d is not a multiple of 16" % len(data))
    return [{
        "form_id": r.i32(),
        "unit_id": r.i32(),
        "event_id": r.i32(),
        "method_id": r.i32(),
    } for _ in range(len(data) // 16)]


def parse_config_ex(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "辅助信息段3")
    return {
        "external_file_paths": r.strings_with_mfc_count(),
        "ec_password": r.string_with_length_prefix(),
        "ec_password_tips": r.string_with_length_prefix(),
        "trailing_bytes": r.remaining(),
    }


def parse_conditional_compilation(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "编译条件信息段")
    activated = r.i32()
    names = r.strings_with_mfc_count()
    features = r.strings_with_mfc_count()
    schemes = [{"name": n, "features": f} for n, f in zip(names, features)]
    return {
        "activated_scheme": activated,
        "schemes": schemes,
        "trailing_bytes": r.remaining(),
    }


def parse_editor_info(data: bytes, encoding: str) -> dict:
    r = Reader(data, encoding, "编辑信息段2")
    count = r.i32() + 1
    tabs = []
    for _ in range(count):
        item = r.bytes_with_length_prefix()
        # item[0] is the tab type id; the rest is the tab payload. The Go dump
        # reports the payload size as data_size, so expose the same value here.
        tabs.append({
            "type_id": item[0] if item else None,
            "size": len(item),
            "data_size": len(item) - 1 if item else 0,
        })
    return {"tabs": tabs, "trailing_bytes": r.remaining()}


# --------------------------------------------------------------------------
# Whole-file decoder
# --------------------------------------------------------------------------


def parse_project(data: bytes, path: str) -> dict:
    sections, file_trailing = scan_sections(data)
    encoding = "gbk"

    result = {
        "generator": "verify/reference.py (independent Python 3 implementation "
                     "of QIQI.EProjectFile decoding)",
        "source": {
            "path": path,
            "size": len(data),
            "sha256": hashlib.sha256(data).hexdigest(),
            "magic": MAGIC.decode("ascii"),
        },
        "sections": [],
        "system_info": None,
        "project_config": None,
        "resource": None,
        "code": None,
        "dependencies": None,
        "initial_modules": None,
        "epackage_files": None,
        "losable": None,
        "folders": None,
        "class_publicities": None,
        "event_indices": None,
        "editor_tabs": None,
        "config_ex": None,
        "conditional_compilation": None,
        "other_sections": [],
        "file_trailing_bytes": file_trailing,
    }

    for section in sections:
        key = section["key"]
        data = section.pop("data")
        item = {
            "key": key,
            "key_hex": section["key_hex"],
            "name": section["name"],
            "index": section["index"],
            "optional": section["optional"],
            "info_checksum": section["info_checksum"],
            "data_checksum": section["data_checksum"],
            "reserved_pad": section["reserved_pad"],
            "offset": section["offset"],
            "data_offset": section["data_offset"],
            "data_length": section["data_length"],
            "parsed": True,
        }
        try:
            if key == KEY_SYSTEM_INFO:
                parsed = parse_system_info(data, encoding)
                result["system_info"] = parsed
                item["parser"] = "system_info"
                # EplDocument switches the encoding after 系统信息段.
                encoding = parsed["section_encoding"]
            elif key == KEY_PROJECT_CONFIG:
                result["project_config"] = parse_project_config(data, encoding)
                item["parser"] = "project_config"
            elif key == KEY_RESOURCE:
                result["resource"] = parse_resource(data, encoding)
                item["parser"] = "resource"
            elif key == KEY_CODE:
                result["code"] = parse_code(data, encoding)
                item["parser"] = "code"
            elif key == KEY_EC_DEPENDENCIES:
                result["dependencies"] = parse_ec_dependencies(data, encoding)
                item["parser"] = "ec_dependencies"
            elif key == KEY_INIT_EC:
                result["initial_modules"] = parse_init_ec(data, encoding)
                item["parser"] = "init_ec"
            elif key == KEY_EPACKAGE_INFO:
                result["epackage_files"] = parse_epackage_info(data, encoding)
                item["parser"] = "epackage_info"
            elif key == KEY_LOSABLE:
                result["losable"] = parse_losable(data, encoding)
                item["parser"] = "losable"
            elif key == KEY_FOLDER:
                result["folders"] = parse_folder(data, encoding)
                item["parser"] = "folder"
            elif key == KEY_CLASS_PUBLICITY:
                result["class_publicities"] = parse_class_publicity(data, encoding)
                item["parser"] = "class_publicity"
            elif key == KEY_EVENT_INDICES:
                result["event_indices"] = parse_event_indices(data, encoding)
                item["parser"] = "event_indices"
            elif key == KEY_PROJECT_CONFIG_EX:
                result["config_ex"] = parse_config_ex(data, encoding)
                item["parser"] = "config_ex"
            elif key == KEY_CONDITIONAL_COMPILE:
                result["conditional_compilation"] = (
                    parse_conditional_compilation(data, encoding))
                item["parser"] = "conditional_compilation"
            elif key == KEY_EDITOR_INFO:
                result["editor_tabs"] = parse_editor_info(data, encoding)
                item["parser"] = "editor_info"
            elif key == KEY_END_OF_FILE:
                if len(data) != 0:
                    raise ParseError("结束段 must be empty, got %d bytes" % len(data))
                item["parser"] = "end_of_file"
            else:
                item["parsed"] = False
                item["parser"] = "raw"
                result["other_sections"].append({
                    "key": key,
                    "key_hex": section["key_hex"],
                    "name": section["name"],
                    "data_length": section["data_length"],
                    "data_hex_prefix": data[:32].hex(),
                })
        except ParseError as exc:
            item["parsed"] = False
            item["parse_error"] = str(exc)
        result["sections"].append(item)

    result["summary"] = make_summary(result)
    return result


def make_summary(result: dict) -> dict:
    resource = result["resource"] or {}
    code = result["code"] or {}
    forms = resource.get("forms") or []
    constants = resource.get("constants") or []
    methods = code.get("methods") or []
    elements = [e for form in forms for e in (form.get("elements") or [])]
    deps = result["dependencies"] or []
    value_type_counts = {}
    for const in constants:
        if const.get("kind") == "const":
            key = str(const.get("value_type"))
            value_type_counts[key] = value_type_counts.get(key, 0) + 1
    return {
        "sections": len(result["sections"]),
        "forms": len(forms),
        "form_elements": len(elements),
        "controls": sum(1 for e in elements if e.get("kind") == "控件"),
        "menus": sum(1 for e in elements if e.get("kind") == "菜单"),
        "constants": len(constants),
        "text_constants": sum(1 for c in constants if c.get("kind") == "const"),
        "value_type_counts": value_type_counts,
        "numeric_constants": value_type_counts.get("23", 0),
        "bool_constants": value_type_counts.get("24", 0),
        "date_constants": value_type_counts.get("25", 0),
        "string_constants": value_type_counts.get("26", 0),
        "image_constants": sum(1 for c in constants if c.get("kind") == "image"),
        "sound_constants": sum(1 for c in constants if c.get("kind") == "sound"),
        "classes": len(code.get("classes") or []),
        "methods": len(methods),
        "methods_with_code": sum(
            1 for m in methods
            if (m.get("code_data") or {}).get("expression_data_size")),
        "global_variables": len(code.get("global_variables") or []),
        "structs": len(code.get("structs") or []),
        "dll_declares": len(code.get("dll_declares") or []),
        "libraries": len(code.get("libraries") or []),
        "dependencies": len(deps),
        "dependency_names": [d.get("name") for d in deps],
        "form_names": [f.get("name") for f in forms],
        "class_names": [c.get("name") for c in code.get("classes") or []],
        "method_names": [m.get("name") for m in methods],
        "text_constant_names": [c.get("name") for c in constants
                                if c.get("kind") == "const"],
        "image_constant_names": [c.get("name") for c in constants
                                 if c.get("kind") == "image"],
        "sound_constant_names": [c.get("name") for c in constants
                                 if c.get("kind") == "sound"],
    }


def main(argv=None) -> int:
    here = os.path.dirname(os.path.abspath(__file__))
    repo = os.path.dirname(here)
    parser = argparse.ArgumentParser(
        description="Independent Python reference parser for 易语言 .e files")
    parser.add_argument("input", nargs="?",
                        default=os.path.join(repo, "testdata", "dns.e"),
                        help="input .e file (default: testdata/dns.e)")
    parser.add_argument("-o", "--output",
                        default=os.path.join(repo, "verify", "expected.json"),
                        help="output JSON path (default: verify/expected.json)")
    parser.add_argument("--stdout", action="store_true",
                        help="also print the JSON to stdout")
    parser.add_argument("--indent", type=int, default=2,
                        help="JSON indentation (default 2)")
    args = parser.parse_args(argv)

    try:
        with open(args.input, "rb") as f:
            data = f.read()
    except OSError as exc:
        print("error: cannot read %s: %s" % (args.input, exc), file=sys.stderr)
        return 2

    try:
        result = parse_project(data, args.input)
    except ParseError as exc:
        print("error: malformed project file: %s" % exc, file=sys.stderr)
        return 1

    if args.output:
        os.makedirs(os.path.dirname(os.path.abspath(args.output)), exist_ok=True)
        with open(args.output, "w", encoding="utf-8") as f:
            json.dump(result, f, ensure_ascii=False, indent=args.indent)
            f.write("\n")
    if args.stdout or not args.output:
        json.dump(result, sys.stdout, ensure_ascii=False, indent=args.indent)
        sys.stdout.write("\n")

    summary = result["summary"]
    print("parsed %s: %d sections, %d forms, %d constants, %d classes, "
          "%d methods, %d global vars, %d structs, %d DLL declares, "
          "%d dependencies"
          % (args.input, summary["sections"], summary["forms"],
             summary["constants"], summary["classes"], summary["methods"],
             summary["global_variables"], summary["structs"],
             summary["dll_declares"], summary["dependencies"]),
          file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
