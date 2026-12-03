#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Compare the Go parser output for testdata/dns.e with the independent Python
reference output (verify/expected.json).

The two implementations are independent:
  * verify/expected.json  is produced by verify/reference.py, written from the
    public-domain C# reference implementation QIQI.EProjectFile;
  * the "actual" side is produced by the Go parser of this repository, via the
    headless command:
        go run ./cmd/elang-dump testdata/dns.e

Usage:
    python3 verify/check.py                      # run go run, then compare
    python3 verify/check.py --go-json /tmp/dns.json
    python3 verify/check.py --expected verify/expected.json -v

Exit code 0 = all mandatory checks pass, 1 = at least one mismatch, 2 = usage /
IO error.

Safety: this program only reads local files and runs the repository's own Go
parser on the pure-data reference file. It never executes any 易语言 binary.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from datetime import datetime, timezone

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(HERE)
DEFAULT_INPUT = os.path.join(REPO, "testdata", "dns.e")
DEFAULT_EXPECTED = os.path.join(HERE, "expected.json")
GO_CMD = ["go", "run", "./cmd/elang-dump", "testdata/dns.e"]

# Go omits zero values in JSON (omitempty), so comparisons must supply the
# same default the field has in the reference output.
MISSING = object()


class Checker:
    def __init__(self, verbose: bool = False):
        self.failures: list[str] = []
        self.warnings: list[str] = []
        self.checks = 0
        self.verbose = verbose

    def ok(self):
        self.checks += 1

    def eq(self, label: str, expected, actual, default=MISSING):
        """Compare one value; `default` fills in an omitted actual value."""
        self.checks += 1
        if actual is MISSING and default is not MISSING:
            actual = default
        if actual is MISSING:
            self.fail(label, "<missing>", expected)
            return False
        if expected != actual:
            self.fail(label, expected, actual)
            return False
        return True

    def eq_num(self, label: str, expected, actual, default=MISSING, rel=1e-9):
        self.checks += 1
        if actual is MISSING and default is not MISSING:
            actual = default
        if actual is MISSING:
            self.fail(label, "<missing>", expected)
            return False
        try:
            if abs(float(expected) - float(actual)) > rel * max(1.0, abs(float(expected))):
                self.fail(label, expected, actual)
                return False
        except (TypeError, ValueError):
            self.fail(label, expected, actual)
            return False
        return True

    def fail(self, label: str, expected, actual):
        self.failures.append("%s: expected %r, got %r"
                             % (label, expected, actual))

    def warn(self, message: str):
        self.warnings.append(message)


def load_json(path: str):
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def run_go_dump(input_path: str) -> dict:
    cmd = ["go", "run", "./cmd/elang-dump", input_path]
    env = dict(os.environ)
    # `source /etc/profile.d/go.sh` equivalent: make sure the go toolchain is
    # on PATH for environments where it is installed outside the default PATH.
    if not any(os.path.exists(os.path.join(p, "go")) for p in env.get("PATH", "").split(os.pathsep)):
        for candidate in ("/usr/local/go/bin", "/usr/lib/go/bin", "/opt/go/bin"):
            if os.path.exists(os.path.join(candidate, "go")):
                env["PATH"] = candidate + os.pathsep + env.get("PATH", "")
                break
    proc = subprocess.run(cmd, cwd=REPO, env=env, capture_output=True)
    if proc.returncode != 0:
        raise RuntimeError(
            "go dump failed (exit %d)\ncmd: %s\nstderr:\n%s"
            % (proc.returncode, " ".join(cmd),
               proc.stderr.decode("utf-8", "replace")))
    return json.loads(proc.stdout.decode("utf-8"))


# --------------------------------------------------------------------------
# Section table
# --------------------------------------------------------------------------

SECTION_FIELDS = (
    ("key", None),
    ("key_hex", None),
    ("name", None),
    ("index", None),
    ("optional", None),
    ("offset", None),
    ("data_offset", None),
    ("data_length", None),
    ("info_checksum", None),
    ("data_checksum", None),
    ("reserved_pad", None),
)


def check_sections(c: Checker, exp: dict, got: dict):
    expected = exp["sections"]
    actual = got.get("sections") or []
    if len(expected) != len(actual):
        c.fail("段表数量", len(expected), len(actual))
        return
    for i, (e, a) in enumerate(zip(expected, actual)):
        label = "段表[%d](%s)" % (i, e.get("key_hex"))
        for field, _ in SECTION_FIELDS:
            c.eq("%s.%s" % (label, field), e.get(field), a.get(field))
        # 结束段 (end-of-file) is intentionally not dispatched by the Go
        # decoder (it has no payload); every other section must be decoded.
        if e.get("key") == 0x07007319:
            continue
        c.eq("%s.parsed" % label, bool(e.get("parsed")), bool(a.get("parsed")))
    # The section table must tile the whole file with no gap / trailing data.
    if actual:
        end = max(s["data_offset"] + s["data_length"] for s in actual)
        c.eq("文件末尾与最后一段一致", exp["source"]["size"], end)
        c.eq("文件无 trailing 数据", exp["file_trailing_bytes"], got.get("file_size", 0) - end)


# --------------------------------------------------------------------------
# System info / project config
# --------------------------------------------------------------------------

SYSTEM_FIELDS = (
    "e_system_version", "e_system_major", "e_system_minor", "language",
    "language_name", "e_project_format_version", "format_major", "format_minor",
    "file_type", "file_type_name", "project_type", "is_source", "is_module",
)

PROJECT_CONFIG_FIELDS = (
    "name", "description", "author", "zip_code", "address", "telephone_number",
    "fax_number", "email", "homepage", "copyright", "version",
    "write_version", "compile_plugins", "export_public_class_method",
)


def check_info_sections(c: Checker, exp: dict, got: dict):
    exp_sys = exp.get("system_info") or {}
    got_sys = got.get("system_info") or {}
    for field in SYSTEM_FIELDS:
        c.eq("系统信息段.%s" % field, exp_sys.get(field), got_sys.get(field))

    exp_pc = exp.get("project_config") or {}
    got_pc = got.get("project_config") or {}
    for field in PROJECT_CONFIG_FIELDS:
        c.eq("用户信息段.%s" % field, exp_pc.get(field), got_pc.get(field))


# --------------------------------------------------------------------------
# Resource section: forms + constants
# --------------------------------------------------------------------------

FORM_FIELDS = ("id", "id_hex", "memory_address", "class", "class_hex",
               "name", "comment")

CONTROL_ZERO = {
    "parent": 0, "tab_index": 0, "cwnd_address": 0,
    "extension_data_size": 0, "left": 0, "top": 0, "width": 0, "height": 0,
    "hot_key": 0, "level": 0, "click_event": 0,
}
CONTROL_FALSE = {
    "visible": False, "disable": False, "tab_stop": False, "locked": False,
    "selected": False,
}
CONTROL_TEXT = {"name": "", "comment": "", "text": ""}

VALUE_TYPE_KIND = {
    22: "空",
    23: "数值",
    24: "逻辑",
    25: "日期",
    26: "文本",
}


def _actual_or(value, default):
    return default if value is None else value


def check_resource(c: Checker, exp: dict, got: dict):
    exp_res = exp.get("resource") or {}
    got_res = got.get("resource") or {}
    exp_forms = exp_res.get("forms") or []
    got_forms = got_res.get("forms") or []
    c.eq("资源段.窗口数量", len(exp_forms), len(got_forms))
    for i, (ef, gf) in enumerate(zip(exp_forms, got_forms)):
        label = "窗口[%d](%s)" % (i, ef.get("name"))
        for field in FORM_FIELDS:
            c.eq("%s.%s" % (label, field), ef.get(field), gf.get(field))
        c.eq("%s.unknown_before_class" % label,
             ef.get("unknown_before_class"), _actual_or(gf.get("unknown_before_class"), 0))
        ee = ef.get("elements") or []
        ge = gf.get("elements") or []
        c.eq("%s.控件数量" % label, len(ee), len(ge))
        for j, (ec, gc) in enumerate(zip(ee, ge)):
            elabel = "%s.控件[%d](%s)" % (label, j, ec.get("name"))
            for field in ("id", "id_hex", "data_type", "kind"):
                c.eq("%s.%s" % (elabel, field), ec.get(field), gc.get(field))
            for field, default in list(CONTROL_TEXT.items()) + list(CONTROL_ZERO.items()):
                c.eq("%s.%s" % (elabel, field),
                     ec.get(field, default), _actual_or(gc.get(field), default))
            for field, default in CONTROL_FALSE.items():
                c.eq("%s.%s" % (elabel, field),
                     ec.get(field, default), _actual_or(gc.get(field), default))
            c.eq("%s.children" % elabel,
                 ec.get("children") or [], gc.get("children") or [])
            ee_events = ec.get("events") or []
            ge_events = gc.get("events") or []
            c.eq("%s.events" % elabel,
                 [(x.get("index"), x.get("method_id")) for x in ee_events],
                 [(x.get("index"), x.get("method_id")) for x in ge_events])

    exp_constants = exp_res.get("constants") or []
    got_constants = got_res.get("constants") or []
    c.eq("资源段.常量数量", len(exp_constants), len(got_constants))
    for i, (ec, gc) in enumerate(zip(exp_constants, got_constants)):
        clabel = "常量[%d](%s)" % (i, ec.get("name"))
        for field in ("id", "id_hex", "flags", "name", "comment"):
            c.eq("%s.%s" % (clabel, field), ec.get(field), gc.get(field))
        if ec.get("kind") == "const":
            want_kind = VALUE_TYPE_KIND.get(ec.get("value_type"))
            c.eq("%s.kind" % clabel, want_kind, gc.get("kind"))
            exp_value = ec.get("value")
            got_value = gc.get("value")
            if ec.get("value_type") == 23:  # float
                c.eq_num("%s.value" % clabel, exp_value, got_value)
            elif ec.get("value_type") == 25:  # OLE automation date
                c.eq("%s.value_type" % clabel, "日期", gc.get("kind"))
            else:
                c.eq("%s.value" % clabel,
                     exp_value if exp_value is not None else None,
                     got_value if got_value is not None else None)
        else:
            want_kind = {"image": "图片", "sound": "声音"}.get(ec.get("kind"))
            c.eq("%s.kind" % clabel, want_kind, gc.get("kind"))
            c.eq("%s.size" % clabel, ec.get("value_size"), _actual_or(gc.get("size"), 0))


# --------------------------------------------------------------------------
# Code section declarations
# --------------------------------------------------------------------------

VARIABLE_FIELDS = ("id", "id_hex", "data_type", "flags", "name", "comment")


def check_variables(c: Checker, label: str, exp_vars: list, got_vars: list):
    got_vars = got_vars or []
    c.eq("%s.count" % label, len(exp_vars), len(got_vars))
    for k, (ev, gv) in enumerate(zip(exp_vars, got_vars)):
        vlabel = "%s[%d](%s)" % (label, k, ev.get("name"))
        for field in VARIABLE_FIELDS:
            c.eq("%s.%s" % (vlabel, field), ev.get(field), gv.get(field))
        c.eq("%s.ubound" % vlabel, ev.get("ubound") or [], gv.get("ubound") or [])


def check_code(c: Checker, exp: dict, got: dict):
    exp_code = exp.get("code") or {}
    got_code = got.get("code") or {}
    for field in ("allocated_id_num", "flag"):
        c.eq("程序段.%s" % field, exp_code.get(field), got_code.get(field))
    c.eq("程序段.main_method", exp_code.get("main_method"),
         _actual_or(got_code.get("main_method"), 0))
    c.eq("程序段.icon_size", exp_code.get("icon_size"),
         _actual_or(got_code.get("icon_size"), 0))
    c.eq("程序段.debug_command_parameters",
         exp_code.get("debug_command_parameters"),
         _actual_or(got_code.get("debug_command_parameters"), ""))

    exp_libs = exp_code.get("libraries") or []
    got_libs = got_code.get("libraries") or []
    c.eq("支持库数量", len(exp_libs), len(got_libs))
    for i, (el, gl) in enumerate(zip(exp_libs, got_libs)):
        llabel = "支持库[%d](%s)" % (i, el.get("name"))
        for field in ("file_name", "guid", "version", "name"):
            c.eq("%s.%s" % (llabel, field), el.get(field), gl.get(field))
        for field in ("min_required_cmd", "min_required_data_type",
                      "min_required_constant"):
            c.eq("%s.%s" % (llabel, field), el.get(field),
                 _actual_or(gl.get(field), 0))

    exp_classes = exp_code.get("classes") or []
    got_classes = got_code.get("classes") or []
    c.eq("程序集数量", len(exp_classes), len(got_classes))
    for i, (ec, gc) in enumerate(zip(exp_classes, got_classes)):
        clabel = "程序集[%d](%s)" % (i, ec.get("name"))
        for field in ("id", "id_hex", "memory_address", "name", "comment"):
            c.eq("%s.%s" % (clabel, field), ec.get(field), gc.get(field))
        c.eq("%s.form" % clabel, ec.get("form") or 0, _actual_or(gc.get("form"), 0))
        c.eq("%s.base_class" % clabel,
             ec.get("base_class") or 0, _actual_or(gc.get("base_class"), 0))
        c.eq("%s.method_ids" % clabel,
             ec.get("method_ids") or [], gc.get("method_ids") or [])
        check_variables(c, clabel + ".变量", ec.get("variables") or [],
                        gc.get("variables") or [])

    exp_methods = exp_code.get("methods") or []
    got_methods = got_code.get("methods") or []
    c.eq("子程序数量", len(exp_methods), len(got_methods))
    for i, (em, gm) in enumerate(zip(exp_methods, got_methods)):
        mlabel = "子程序[%d](%s)" % (i, em.get("name"))
        for field in ("id", "id_hex", "memory_address", "flags",
                      "return_data_type", "name", "comment"):
            c.eq("%s.%s" % (mlabel, field), em.get(field), gm.get(field))
        c.eq("%s.class" % mlabel, em.get("class") or 0,
             _actual_or(gm.get("class"), 0))
        exp_cd = em.get("code_data") or {}
        got_cd = gm.get("code_data") or {}
        for field in ("line_offset_size", "block_offset_size",
                      "method_reference_size", "variable_reference_size",
                      "constant_reference_size", "expression_data_size"):
            c.eq("%s.code_data.%s" % (mlabel, field), exp_cd.get(field),
                 _actual_or(got_cd.get(field), 0))
        check_variables(c, mlabel + ".局部变量", em.get("variables") or [],
                        gm.get("variables") or [])
        check_variables(c, mlabel + ".参数", em.get("parameters") or [],
                        gm.get("parameters") or [])

    check_variables(c, "全局变量", exp_code.get("global_variables") or [],
                    got_code.get("global_variables") or [])

    exp_structs = exp_code.get("structs") or []
    got_structs = got_code.get("structs") or []
    c.eq("数据类型数量", len(exp_structs), len(got_structs))
    for i, (es, gs) in enumerate(zip(exp_structs, got_structs)):
        slabel = "数据类型[%d](%s)" % (i, es.get("name"))
        for field in ("id", "id_hex", "memory_address", "flags", "name", "comment"):
            c.eq("%s.%s" % (slabel, field), es.get(field), gs.get(field))
        check_variables(c, slabel + ".成员", es.get("members") or [],
                        gs.get("members") or [])

    exp_dlls = exp_code.get("dll_declares") or []
    got_dlls = got_code.get("dll_declares") or []
    c.eq("DLL命令数量", len(exp_dlls), len(got_dlls))
    for i, (ed, gd) in enumerate(zip(exp_dlls, got_dlls)):
        dlabel = "DLL命令[%d](%s)" % (i, ed.get("name"))
        for field in ("id", "id_hex", "memory_address", "flags",
                      "return_data_type", "name", "comment",
                      "library_name", "entry_point"):
            c.eq("%s.%s" % (dlabel, field), ed.get(field), gd.get(field))
        check_variables(c, dlabel + ".参数", ed.get("parameters") or [],
                        gd.get("parameters") or [])


# --------------------------------------------------------------------------
# Dependencies and optional sections
# --------------------------------------------------------------------------

def parse_time(value):
    if not value:
        return None
    text = str(value).replace("Z", "+00:00")
    try:
        return datetime.fromisoformat(text)
    except ValueError:
        return None


def check_dependencies(c: Checker, exp: dict, got: dict):
    expected = exp.get("dependencies") or []
    actual = got.get("dependencies") or []
    c.eq("依赖模块数量", len(expected), len(actual))
    for i, (ed, gd) in enumerate(zip(expected, actual)):
        dlabel = "依赖模块[%d](%s)" % (i, ed.get("name"))
        for field in ("info_version", "file_size", "name", "path", "defined_ids"):
            c.eq("%s.%s" % (dlabel, field), ed.get(field), gd.get(field))
        c.eq("%s.re_export" % dlabel, bool(ed.get("re_export")),
             bool(gd.get("re_export")))
        exp_time = parse_time(ed.get("file_last_modified"))
        got_time = parse_time(gd.get("file_modified"))
        if exp_time is None or got_time is None:
            c.fail("%s.file_modified" % dlabel,
                   ed.get("file_last_modified"), gd.get("file_modified"))
        else:
            c.checks += 1
            if abs((exp_time - got_time).total_seconds()) > 0.001:
                c.fail("%s.file_modified" % dlabel,
                       ed.get("file_last_modified"), gd.get("file_modified"))


def check_optional_sections(c: Checker, exp: dict, got: dict):
    exp_im = exp.get("initial_modules") or {}
    got_im = got.get("initial_modules") or {}
    c.eq("初始模块段.ec_names", exp_im.get("ec_names") or [],
         got_im.get("ec_names") or [])
    c.eq("初始模块段.init_methods", exp_im.get("init_methods") or [],
         got_im.get("init_methods") or [])

    exp_tabs = (exp.get("editor_tabs") or {}).get("tabs") or []
    got_tabs = got.get("editor_tabs") or []
    c.eq("编辑信息段.tab 数量", len(exp_tabs), len(got_tabs))
    for i, (et, gt) in enumerate(zip(exp_tabs, got_tabs)):
        c.eq("编辑信息段.tab[%d].type_id" % i, et.get("type_id"), gt.get("type_id"))
        c.eq("编辑信息段.tab[%d].data_size" % i, et.get("data_size"),
             _actual_or(gt.get("data_size"), 0))

    exp_cp = exp.get("class_publicities") or []
    got_cp = got.get("class_publicities") or []
    c.eq("辅助信息段2 数量", len(exp_cp), len(got_cp))
    for i, (ec, gc) in enumerate(zip(exp_cp, got_cp)):
        for field in ("class", "flags"):
            c.eq("辅助信息段2[%d].%s" % (i, field), ec.get(field), gc.get(field))

    exp_ei = exp.get("event_indices") or []
    got_ei = got.get("event_indices") or []
    c.eq("辅助信息段1 数量", len(exp_ei), len(got_ei))
    for i, (ee, ge) in enumerate(zip(exp_ei, got_ei)):
        for field in ("form_id", "unit_id", "event_id", "method_id"):
            c.eq("辅助信息段1[%d].%s" % (i, field), ee.get(field), ge.get(field))

    exp_los = exp.get("losable") or {}
    got_los = got.get("losable") or {}
    c.eq("可丢失程序段.out_file", exp_los.get("out_file"),
         _actual_or(got_los.get("out_file"), ""))
    exp_removed = exp_los.get("removed_definitions") or []
    got_removed = got_los.get("removed_definitions") or []
    c.eq("可丢失程序段.removed_definitions 数量", len(exp_removed), len(got_removed))
    for i, (er, gr) in enumerate(zip(exp_removed, got_removed)):
        c.eq("可丢失程序段.removed[%d].id" % i, er.get("id"), gr.get("id"))
        c.eq("可丢失程序段.removed[%d].name" % i, er.get("name"), gr.get("name"))


def check_warnings(c: Checker, got: dict):
    warnings = got.get("warnings") or []
    c.eq("Go 解析警告数量", 0, len(warnings))
    for warning in warnings:
        c.warn("Go parser warning: %s" % warning)


def check_code_text(c: Checker, exp: dict, got: dict, allow_missing: bool):
    """Cross-check the method-body rendering against independent expectations.

    The Python reference parser does not parse bytecode, but it *does* measure
    each method's ExpressionData size.  dns.e contains exactly two kinds of
    bodies (measured independently):

      * 1772 module-interface stubs whose ExpressionData is the 19-byte
        empty-call placeholder; they decode to an empty statement block, so an
        empty CodeText is correct and no text may be invented;
      * 7 real event handlers (ExpressionData 261..750 bytes) which must render
        non-empty CodeText or report a ParseError.
    """
    exp_methods = (exp.get("code") or {}).get("methods") or []
    got_methods = (got.get("code") or {}).get("methods") or []
    if len(exp_methods) != len(got_methods):
        c.fail("子程序数量(代码文本检查)", len(exp_methods), len(got_methods))
        return 0, len(exp_methods)
    real = [i for i, m in enumerate(exp_methods)
            if (m.get("code_data") or {}).get("expression_data_size") != 19]
    rendered, parse_errors = 0, 0
    missing, unexpected = [], []
    rendered_names = []
    for i, (e, m) in enumerate(zip(exp_methods, got_methods)):
        text = (m.get("code_text") or "").strip()
        parse_error = (m.get("parse_error") or "").strip()
        if text:
            rendered += 1
            rendered_names.append((m.get("name") or e.get("name")))
        if parse_error:
            parse_errors += 1
        expected_size = (e.get("code_data") or {}).get("expression_data_size")
        if expected_size != 19 and not (text or parse_error):
            missing.append(m.get("name") or e.get("name"))
        if expected_size == 19 and text:
            unexpected.append(m.get("name") or e.get("name"))
    # code_parsed is the Go parser's "ExpressionData decoded into a statement
    # tree" flag.  It must be true for every method of dns.e, including the
    # 1772 stubs that legitimately render to an empty string.
    missing_flag = [m for m in got_methods if "code_parsed" not in m]
    if missing_flag:
        c.fail("Go JSON 缺少 code_parsed 字段", "每个子程序都有", "%d 个没有" % len(missing_flag))
    else:
        parsed_count = sum(1 for m in got_methods if m.get("code_parsed") is True)
        c.eq("代码字节流解析成功(code_parsed)的子程序数", len(got_methods), parsed_count)
    if not allow_missing:
        c.eq("有实际字节码的子程序数", len(real), rendered)
        c.eq("有实际字节码但既无 CodeText 也无 ParseError", 0, len(missing))
        c.eq("19 字节空占位子程序不应渲染文本", 0, len(unexpected))
    c.checks += 1
    if len(missing) > 0:
        c.fail("缺失代码文本的子程序（示例前 10 个）", "无", ", ".join(missing[:10]))
    return rendered, parse_errors, rendered_names


# --------------------------------------------------------------------------
# Main
# --------------------------------------------------------------------------

def main(argv=None) -> int:
    parser = argparse.ArgumentParser(
        description="Compare Go parser output with the independent Python "
                    "reference (verify/expected.json).")
    parser.add_argument("input", nargs="?", default=DEFAULT_INPUT,
                        help="input .e file (default: testdata/dns.e)")
    parser.add_argument("--expected", default=DEFAULT_EXPECTED,
                        help="reference JSON from verify/reference.py")
    parser.add_argument("--go-json", default=None,
                        help="reuse an existing `go run ./cmd/elang-dump` JSON "
                             "instead of running the parser again")
    parser.add_argument("--allow-missing-code-text", action="store_true",
                        help="do not fail when a method with real bytecode has "
                             "neither CodeText nor ParseError (debugging only)")
    parser.add_argument("-v", "--verbose", action="store_true")
    args = parser.parse_args(argv)

    try:
        exp = load_json(args.expected)
    except OSError as exc:
        print("error: cannot read expected JSON %s: %s" % (args.expected, exc),
              file=sys.stderr)
        return 2
    try:
        if args.go_json:
            got = load_json(args.go_json)
        else:
            print("running: cd %s && go run ./cmd/elang-dump %s"
                  % (REPO, os.path.relpath(args.input, REPO)), file=sys.stderr)
            got = run_go_dump(os.path.abspath(args.input))
    except (OSError, RuntimeError, ValueError) as exc:
        print("error: %s" % exc, file=sys.stderr)
        return 2

    c = Checker(verbose=args.verbose)
    check_info_sections(c, exp, got)
    check_sections(c, exp, got)
    check_resource(c, exp, got)
    check_code(c, exp, got)
    check_dependencies(c, exp, got)
    check_optional_sections(c, exp, got)
    check_warnings(c, got)
    rendered, parse_errors, rendered_names = check_code_text(
        c, exp, got, args.allow_missing_code_text)

    print()
    print("=== 独立验证：Python 参考实现 vs Go 解析器 ===")
    print("输入文件 : %s" % exp["source"]["path"])
    print("SHA-256  : %s" % exp["source"]["sha256"])
    print("参考实现 : verify/reference.py -> %s" % args.expected)
    print("Go 输出  : %s" % (args.go_json or "go run ./cmd/elang-dump"))
    print("比较项   : %d" % c.checks)
    exp_methods = (exp.get("code") or {}).get("methods") or []
    stub_methods = sum(
        1 for m in exp_methods
        if (m.get("code_data") or {}).get("expression_data_size") == 19)
    print("子程序代码文本 : %d 个渲染出文本, %d 个 ParseError, %d 个为 19 字节空占位"
          % (rendered, parse_errors, stub_methods))
    if rendered_names and args.verbose:
        for name in rendered_names:
            print("  渲染: %s" % name)
    if c.warnings:
        print("\n警告 (%d):" % len(c.warnings))
        for warning in c.warnings:
            print("  WARN %s" % warning)
    if c.failures:
        print("\n失败 (%d):" % len(c.failures))
        for failure in c.failures:
            print("  FAIL %s" % failure)
        print("\nRESULT: FAIL")
        return 1
    print("\nRESULT: PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())
