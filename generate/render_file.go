package generate

import (
	"bytes"
	"go/format"
	"strings"

	"github.com/a-h/templ/generator"
	parser "github.com/a-h/templ/parser/v2"
)

func emitGo(tf *parser.TemplateFile, rel string) ([]byte, error) {
	var out bytes.Buffer
	if _, err := generator.Generate(tf, &out,
		generator.WithVersion(templVersion),
		generator.WithFileName(rel),
	); err != nil {
		return nil, err
	}
	return format.Source(out.Bytes())
}

func elementText(el *parser.Element) (string, error) {
	var sb strings.Builder
	for _, c := range el.Children {
		if t, ok := c.(*parser.Text); ok {
			sb.WriteString(t.Value)
		}
	}
	return sb.String(), nil
}
