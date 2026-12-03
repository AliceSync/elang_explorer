package app

import "github.com/egoist/mygo/ui/editor"

// codeStateCache is one cached read-only code editor: its text and its editor
// state, which keeps the scroll position and selections across frames.
type codeStateCache struct {
	text  string
	state *editor.State
}

// codeState returns a read-only, syntax-highlighted editor state for text,
// cached by key so that scroll position survives frames.
func (a *App) codeState(key, text string) *editor.State {
	if c, ok := a.codeStates[key]; ok && c.text == text {
		return c.state
	}
	buf := editor.NewBuffer(text)
	buf.SetLanguage(eplLanguage())
	state := &editor.State{
		Buffer:      buf,
		ReadOnly:    true,
		TabSize:     4,
		SoftWrap:    false,
		LineNumbers: editor.LineNumbersOn,
	}
	if a.codeStates == nil {
		a.codeStates = make(map[string]*codeStateCache)
	}
	a.codeStates[key] = &codeStateCache{text: text, state: state}
	return state
}

// sourceCodeState returns the cached editor for the whole project's IDE-style
// source text.
func (a *App) sourceCodeState() (string, *editor.State) {
	text := a.sourceText
	return text, a.codeState("source", text)
}
