package app

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

// This file teaches mygo's code editor the 易语言 text-code syntax used by the
// IDE-style source view: dot-prefixed keywords, single-quote comments,
// Chinese quotation-mark strings, #constants, numbers and operators.

var eplLangOnce sync.Once
var eplLang *editor.Language

// eplLanguage returns the syntax definition used by the read-only code views.
func eplLanguage() *editor.Language {
	eplLangOnce.Do(func() {
		eplLang = &editor.Language{
			Name:        "易语言",
			Extensions:  []string{".e", ".ec"},
			LineComment: "'",
			TabSize:     4,
			Brackets: []editor.BracketPair{
				{Open: "(", Close: ")"},
				{Open: "【", Close: "】"},
			},
			WordChars: "_.·",
			Tokenizer: editor.TokenizerFunc(tokenizeEPL),
		}
	})
	return eplLang
}

// eplKeywords are the dot-prefixed declaration and control-flow keywords, the
// longest first so that e.g. ".如果真结束" wins over ".如果真".
var eplKeywords = []string{
	".判断循环首", ".判断循环尾", ".循环判断首", ".循环判断尾",
	".计次循环首", ".计次循环尾", ".变量循环首", ".变量循环尾",
	".判断开始", ".判断结束", ".如果真结束", ".如果结束",
	".程序集变量", ".局部变量", ".子程序", ".参数", ".成员",
	".数据类型", ".DLL命令", ".常量", ".程序集", ".如果真",
	".如果", ".否则", ".判断", ".默认", ".版本", ".支持库", ".窗口", ".类",
}

// eplKeywordEnd returns the byte length of the dot-prefixed keyword at the
// start of line, or 0 when line does not start with one.
func eplKeywordEnd(line string) int {
	for _, kw := range eplKeywords {
		if !strings.HasPrefix(line, kw) {
			continue
		}
		if len(line) == len(kw) {
			return len(kw)
		}
		r, _ := utf8.DecodeRuneInString(line[len(kw):])
		if r == ' ' || r == '\t' || r == '(' || r == ')' || r == '（' || r == '）' || r == ',' || r == '，' || r == ':' || r == '：' {
			return len(kw)
		}
	}
	return 0
}

var eplTypeNames = map[string]struct{}{
	"字节型": {}, "短整数型": {}, "整数型": {}, "长整数型": {},
	"小数型": {}, "双精度小数型": {}, "逻辑型": {}, "日期时间型": {},
	"文本型": {}, "字节集": {}, "通用型": {}, "子程序指针": {}, "条件语句型": {},
}

var eplLiterals = map[string]struct{}{"真": {}, "假": {}, "空": {}}

// tokenizeEPL highlights one line. State is unused: no 易语言 token spans lines.
func tokenizeEPL(line string, state uint64, tokens []editor.Token) ([]editor.Token, uint64) {
	tokens = tokens[:0]
	last := 0
	// emit colors [start, end) with kind, leaving any gap as plain text.
	emit := func(start, end int, kind editor.TokenKind) {
		if end <= start {
			return
		}
		if start > last {
			tokens = append(tokens, editor.Token{End: start, Kind: editor.TokenText})
		}
		tokens = append(tokens, editor.Token{End: end, Kind: kind})
		last = end
	}

	// A declaration/control keyword at the start of the line.
	if i := skipSpaces(line, 0); i < len(line) && line[i] == '.' {
		if n := eplKeywordEnd(line[i:]); n > 0 {
			emit(i, i+n, editor.TokenKeyword)
		}
	}

	i := last
	for i < len(line) {
		r, size := utf8.DecodeRuneInString(line[i:])
		switch {
		case r == '\'':
			emit(i, len(line), editor.TokenComment)
			i = len(line)
		case r == '“':
			start := i
			i += size
			found := false
			for i < len(line) {
				rr, ss := utf8.DecodeRuneInString(line[i:])
				i += ss
				if rr == '”' {
					found = true
					break
				}
			}
			_ = found
			emit(start, i, editor.TokenString)
		case r == '"':
			start := i
			i++
			for i < len(line) && line[i] != '"' {
				i++
			}
			if i < len(line) {
				i++
			}
			emit(start, i, editor.TokenString)
		case r == '#':
			start := i
			i += size
			for i < len(line) {
				rr, ss := utf8.DecodeRuneInString(line[i:])
				if !isWordRune(rr) {
					break
				}
				i += ss
			}
			emit(start, i, editor.TokenConstant)
		case unicode.IsDigit(r):
			start := i
			i += size
			for i < len(line) {
				rr, ss := utf8.DecodeRuneInString(line[i:])
				if !(unicode.IsDigit(rr) || unicode.IsLetter(rr) || rr == '.' || rr == '_') {
					break
				}
				i += ss
			}
			emit(start, i, editor.TokenNumber)
		case strings.HasPrefix(line[i:], "::"):
			start := i
			i += 2
			emit(start, i, editor.TokenOperator)
		case isWordRune(r):
			start := i
			i += size
			for i < len(line) {
				rr, ss := utf8.DecodeRuneInString(line[i:])
				if !(isWordRune(rr) || unicode.IsDigit(rr)) {
					break
				}
				i += ss
			}
			word := line[start:i]
			kind := editor.TokenText
			if _, ok := eplTypeNames[word]; ok {
				kind = editor.TokenType
			} else if _, ok := eplLiterals[word]; ok {
				kind = editor.TokenConstant
			}
			emit(start, i, kind)
		case strings.ContainsRune("=+-*/%<>!&|?~", r):
			start := i
			i += size
			for i < len(line) && i < start+3 && strings.ContainsRune("=<>!&|?", rune(line[i])) {
				i++
			}
			emit(start, i, editor.TokenOperator)
		case strings.ContainsRune("()（）[]【】,，.。:：;；", r):
			start := i
			i += size
			emit(start, i, editor.TokenPunctuation)
		default:
			i += size
		}
	}
	if last < len(line) {
		tokens = append(tokens, editor.Token{End: len(line), Kind: editor.TokenText})
	}
	return tokens, 0
}

func skipSpaces(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || r == '·'
}
