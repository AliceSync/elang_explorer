package epl

import (
	"fmt"

	"github.com/alicesync/elang_explorer/internal/codedata"
)

// init installs the method body renderer. Keeping it in a separate file means
// the container/declaration parser can be used (and tested) without caring
// about the code renderer.
func init() {
	codeTextBuilder = func(doc *Document, m *MethodInfo, cs *Charset) (string, error) {
		if len(m.CodeData.ExpressionData) == 0 {
			return "", nil
		}
		block, err := codedata.ParseStatementBlock(m.CodeData.ExpressionData, cs.Decode)
		if err != nil {
			return "", fmt.Errorf("%v", err)
		}
		m.Code = block
		m.CodeParsed = true
		return block.Render(doc, 0), nil
	}
}
