// Package codedata decodes the 易语言 method-body byte stream ("ExpressionData")
// into a statement/expression tree and renders it as readable 易语言-like
// source code.
//
// The byte stream is a structured bytecode: control-flow starts and ends are
// marked by dedicated opcodes, expressions are prefix-encoded, and calls carry
// their parameter list inline. The decoder is a pure function over untrusted
// bytes: it never executes anything and returns an error (never a panic) on
// malformed input.
//
// The layout follows the public-domain QIQI.EProjectFile implementation
// (CodeDataParser.cs, Statements/*, Expressions/*).
package codedata

import (
	"fmt"
	"strings"
)

// Resolver resolves ids and names used by the renderer. It is implemented by
// epl.Document, so this package stays independent from the container format.
type Resolver interface {
	// UserName returns the user defined name of an id (variables, methods,
	// types, windows, constants, ...).
	UserName(id int) string
	// DataTypeName returns the display name of a data type id.
	DataTypeName(id int) string
	// LibCmdName returns a support library command name (or a placeholder).
	LibCmdName(lib, id int) string
	// LibTypeName returns a support library data type name.
	LibTypeName(lib, id int) string
	// LibConstName returns a support library constant name.
	LibConstName(lib, id int) string
	// LibTypeMemberName returns a member name of a support library data type.
	LibTypeMemberName(lib, typeID, memberID int) string
	// MethodClassID returns the owning class id of a method, or 0.
	MethodClassID(methodID int) int
}

// Expression is one expression node of a method body.
type Expression interface {
	// Render writes the expression in 易语言-like syntax. lowestPrecedence is
	// used by operator expressions to decide whether parentheses are needed;
	// pass a large value at the top level.
	Render(w *strings.Builder, r Resolver, lowestPrecedence int)
}

// Statement is one statement node of a method body.
type Statement interface {
	// Kind is a short Chinese label for display in a tree view.
	Kind() string
	// Render writes the statement and its nested blocks.
	Render(w *strings.Builder, r Resolver, indent int)
}

// StatementBlock is an ordered list of statements.
type StatementBlock struct {
	Statements []Statement
}

// Len returns the number of statements.
func (b *StatementBlock) Len() int {
	if b == nil {
		return 0
	}
	return len(b.Statements)
}

// Render returns the block as source code with the given indentation level.
func (b *StatementBlock) Render(r Resolver, indent int) string {
	if b == nil {
		return ""
	}
	var sb strings.Builder
	for i, stmt := range b.Statements {
		if i > 0 {
			sb.WriteByte('\n')
		}
		stmt.Render(&sb, r, indent)
	}
	return sb.String()
}

// toString formats a recovered panic value.
func toString(v any) string { return fmt.Sprint(v) }

// renderTo writes the block with the given indentation.
func (b *StatementBlock) renderTo(w *strings.Builder, r Resolver, indent int) {
	w.WriteString(b.Render(r, indent))
}

// ParseStatementBlock decodes one method body. decode converts a byte string
// from the project's character set to UTF-8; pass epl.Charset.Decode.
func ParseStatementBlock(data []byte, decode func([]byte) string) (block *StatementBlock, err error) {
	if decode == nil {
		decode = func(b []byte) string { return string(b) }
	}
	p := &parser{data: data, decode: decode}
	defer func() {
		if v := recover(); v != nil {
			block = nil
			if pe, ok := v.(*parseError); ok {
				err = pe
				return
			}
			// Turn any unexpected runtime panic into an error: method bodies
			// come from untrusted files and must never crash the process.
			err = &parseError{Msg: "内部错误: " + toString(v), Off: p.pos}
		}
	}()
	block = p.parseStatementBlock()
	if p.pos != len(p.data) {
		return block, &parseError{Msg: "statement block did not consume all bytes", Off: p.pos}
	}
	return block, nil
}
