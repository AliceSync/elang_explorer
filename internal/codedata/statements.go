package codedata

import "strings"

// ExpressionStatement is a normal call statement (0x6A).
type ExpressionStatement struct {
	Expr    Expression
	Comment string
	Mask    bool
}

// UnexaminedStatement is a statement whose source could not be decoded by the
// IDE; it is kept verbatim as text.
type UnexaminedStatement struct {
	Code string
	Mask bool
}

// IfStatement is "如果真" (0x6C).
type IfStatement struct {
	Condition  Expression
	Block      *StatementBlock
	Unexamined string
	Comment    string
	Mask       bool
}

// IfElseStatement is "如果/否则" (0x6B).
type IfElseStatement struct {
	Condition    Expression
	BlockOnTrue  *StatementBlock
	BlockOnFalse *StatementBlock
	Unexamined   string
	Comment      string
	Mask         bool
}

// SwitchCase is one case of a "判断" statement.
type SwitchCase struct {
	Condition  Expression
	Block      *StatementBlock
	Unexamined string
	Comment    string
	Mask       bool
}

// SwitchStatement is "判断" (0x6D).
type SwitchStatement struct {
	Cases        []SwitchCase
	DefaultBlock *StatementBlock
}

// WhileStatement is "判断循环" (0x70 library method 3).
type WhileStatement struct {
	Condition      Expression
	Block          *StatementBlock
	Unexamined     string
	CommentOnStart string
	CommentOnEnd   string
	MaskOnStart    bool
	MaskOnEnd      bool
}

// DoWhileStatement is "循环判断" (0x70 library method 5).
type DoWhileStatement struct {
	Condition      Expression
	Block          *StatementBlock
	Unexamined     string
	CommentOnStart string
	CommentOnEnd   string
	MaskOnStart    bool
	MaskOnEnd      bool
}

// CounterStatement is "计次循环" (0x70 library method 7).
type CounterStatement struct {
	Count          Expression
	Var            Expression
	Block          *StatementBlock
	Unexamined     string
	CommentOnStart string
	CommentOnEnd   string
	MaskOnStart    bool
	MaskOnEnd      bool
}

// ForStatement is "变量循环" (0x70 library method 9).
type ForStatement struct {
	Start          Expression
	End            Expression
	Step           Expression
	Var            Expression
	Block          *StatementBlock
	Unexamined     string
	CommentOnStart string
	CommentOnEnd   string
	MaskOnStart    bool
	MaskOnEnd      bool
}

func writeIndent(w *strings.Builder, indent int) {
	for i := 0; i < indent; i++ {
		w.WriteString("    ")
	}
}

func writeMask(w *strings.Builder, mask bool) {
	if mask {
		w.WriteString("' ")
	}
}

func writeComment(w *strings.Builder, comment string) {
	if comment != "" {
		w.WriteString("  ' ")
		w.WriteString(comment)
	}
}

// Kind implements Statement.
func (s *ExpressionStatement) Kind() string { return "表达式/调用" }

// Kind implements Statement.
func (s *UnexaminedStatement) Kind() string { return "未解析代码" }

// Kind implements Statement.
func (s *IfStatement) Kind() string { return "如果真" }

// Kind implements Statement.
func (s *IfElseStatement) Kind() string { return "如果" }

// Kind implements Statement.
func (s *SwitchStatement) Kind() string { return "判断" }

// Kind implements Statement.
func (s *WhileStatement) Kind() string { return "判断循环" }

// Kind implements Statement.
func (s *DoWhileStatement) Kind() string { return "循环判断" }

// Kind implements Statement.
func (s *CounterStatement) Kind() string { return "计次循环" }

// Kind implements Statement.
func (s *ForStatement) Kind() string { return "变量循环" }

// Render implements Statement.
func (s *ExpressionStatement) Render(w *strings.Builder, r Resolver, indent int) {
	writeIndent(w, indent)
	writeMask(w, s.Mask)
	if s.Expr != nil {
		renderExpr(w, r, s.Expr, int(^uint(0)>>1))
	}
	if s.Comment != "" {
		if s.Expr == nil {
			w.WriteString("' ")
		} else {
			w.WriteString("  ' ")
		}
		w.WriteString(s.Comment)
	}
}

// Render implements Statement.
func (s *UnexaminedStatement) Render(w *strings.Builder, r Resolver, indent int) {
	writeIndent(w, indent)
	writeMask(w, s.Mask)
	w.WriteString(s.Code)
}

// Render implements Statement.
func (s *IfStatement) Render(w *strings.Builder, r Resolver, indent int) {
	writeIndent(w, indent)
	writeMask(w, s.Mask)
	if s.Unexamined == "" {
		w.WriteString(".如果真 (")
		renderExpr(w, r, s.Condition, int(^uint(0)>>1))
		w.WriteByte(')')
	} else {
		w.WriteByte('.')
		w.WriteString(s.Unexamined)
	}
	writeComment(w, s.Comment)
	w.WriteByte('\n')
	s.Block.renderTo(w, r, indent+1)
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, s.Mask)
	w.WriteString(".如果真结束")
}

// Render implements Statement.
func (s *IfElseStatement) Render(w *strings.Builder, r Resolver, indent int) {
	writeIndent(w, indent)
	writeMask(w, s.Mask)
	if s.Unexamined == "" {
		w.WriteString(".如果 (")
		renderExpr(w, r, s.Condition, int(^uint(0)>>1))
		w.WriteByte(')')
	} else {
		w.WriteByte('.')
		w.WriteString(s.Unexamined)
	}
	writeComment(w, s.Comment)
	w.WriteByte('\n')
	s.BlockOnTrue.renderTo(w, r, indent+1)
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, s.Mask)
	w.WriteString(".否则\n")
	s.BlockOnFalse.renderTo(w, r, indent+1)
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, s.Mask)
	w.WriteString(".如果结束")
}

// Render implements Statement.
func (s *SwitchStatement) Render(w *strings.Builder, r Resolver, indent int) {
	if len(s.Cases) == 0 {
		return
	}
	first := s.Cases[0]
	writeIndent(w, indent)
	writeMask(w, first.Mask)
	if first.Unexamined == "" {
		w.WriteString(".判断开始 (")
		renderExpr(w, r, first.Condition, int(^uint(0)>>1))
		w.WriteByte(')')
	} else {
		w.WriteString(".判断开始")
		trimmed := strings.TrimSpace(first.Unexamined)
		if strings.HasPrefix(trimmed, "判断") {
			w.WriteString(strings.TrimPrefix(trimmed, "判断"))
		} else {
			w.WriteString(" ")
			w.WriteString(trimmed)
		}
	}
	writeComment(w, first.Comment)
	w.WriteByte('\n')
	first.Block.renderTo(w, r, indent+1)
	for _, c := range s.Cases[1:] {
		w.WriteByte('\n')
		writeIndent(w, indent)
		writeMask(w, c.Mask)
		if c.Unexamined == "" {
			w.WriteString(".判断 (")
			renderExpr(w, r, c.Condition, int(^uint(0)>>1))
			w.WriteByte(')')
		} else {
			w.WriteByte('.')
			w.WriteString(c.Unexamined)
		}
		writeComment(w, c.Comment)
		w.WriteByte('\n')
		c.Block.renderTo(w, r, indent+1)
	}
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, first.Mask)
	w.WriteString(".默认\n")
	s.DefaultBlock.renderTo(w, r, indent+1)
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, first.Mask)
	w.WriteString(".判断结束")
}

// Render implements Statement.
func (s *WhileStatement) Render(w *strings.Builder, r Resolver, indent int) {
	writeIndent(w, indent)
	writeMask(w, s.MaskOnStart)
	if s.Unexamined == "" {
		w.WriteString(".判断循环首 (")
		renderExpr(w, r, s.Condition, int(^uint(0)>>1))
		w.WriteByte(')')
	} else {
		w.WriteByte('.')
		w.WriteString(s.Unexamined)
	}
	writeComment(w, s.CommentOnStart)
	w.WriteByte('\n')
	s.Block.renderTo(w, r, indent+1)
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, s.MaskOnEnd)
	w.WriteString(".判断循环尾 ()")
	writeComment(w, s.CommentOnEnd)
}

// Render implements Statement.
func (s *DoWhileStatement) Render(w *strings.Builder, r Resolver, indent int) {
	writeIndent(w, indent)
	writeMask(w, s.MaskOnStart)
	w.WriteString(".循环判断首 ()")
	writeComment(w, s.CommentOnStart)
	w.WriteByte('\n')
	s.Block.renderTo(w, r, indent+1)
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, s.MaskOnEnd)
	if s.Unexamined == "" {
		w.WriteString(".循环判断尾 (")
		renderExpr(w, r, s.Condition, int(^uint(0)>>1))
		w.WriteByte(')')
	} else {
		w.WriteByte('.')
		w.WriteString(s.Unexamined)
	}
	writeComment(w, s.CommentOnEnd)
}

// Render implements Statement.
func (s *CounterStatement) Render(w *strings.Builder, r Resolver, indent int) {
	writeIndent(w, indent)
	writeMask(w, s.MaskOnStart)
	if s.Unexamined == "" {
		w.WriteString(".计次循环首 (")
		renderExpr(w, r, s.Count, int(^uint(0)>>1))
		w.WriteString(", ")
		renderExpr(w, r, s.Var, int(^uint(0)>>1))
		w.WriteByte(')')
	} else {
		w.WriteByte('.')
		w.WriteString(s.Unexamined)
	}
	writeComment(w, s.CommentOnStart)
	w.WriteByte('\n')
	s.Block.renderTo(w, r, indent+1)
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, s.MaskOnEnd)
	w.WriteString(".计次循环尾 ()")
	writeComment(w, s.CommentOnEnd)
}

// Render implements Statement.
func (s *ForStatement) Render(w *strings.Builder, r Resolver, indent int) {
	writeIndent(w, indent)
	writeMask(w, s.MaskOnStart)
	if s.Unexamined == "" {
		w.WriteString(".变量循环首 (")
		renderExpr(w, r, s.Start, int(^uint(0)>>1))
		w.WriteString(", ")
		renderExpr(w, r, s.End, int(^uint(0)>>1))
		w.WriteString(", ")
		renderExpr(w, r, s.Step, int(^uint(0)>>1))
		w.WriteString(", ")
		renderExpr(w, r, s.Var, int(^uint(0)>>1))
		w.WriteByte(')')
	} else {
		w.WriteByte('.')
		w.WriteString(s.Unexamined)
	}
	writeComment(w, s.CommentOnStart)
	w.WriteByte('\n')
	s.Block.renderTo(w, r, indent+1)
	w.WriteByte('\n')
	writeIndent(w, indent)
	writeMask(w, s.MaskOnEnd)
	w.WriteString(".变量循环尾 ()")
	writeComment(w, s.CommentOnEnd)
}
