package generate

import (
	"bytes"
	"go/format"
	"path/filepath"
	"strings"

	"github.com/a-h/templ/generator"
	parser "github.com/a-h/templ/parser/v2"
)

func templateGoPath(path string) string {
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + "_" + ext[1:] + ".go"
}

func renderTemplateGo(tf *parser.TemplateFile, rel string, templatic bool) ([]byte, error) {
	out, err := emitGo(tf, filepath.ToSlash(rel))
	if err != nil {
		return nil, err
	}
	if !templatic {
		return pruneUnusedTemplaticImport(rewriteTemplImports(out))
	}
	out, err = pruneUnusedTemplaticImport(out)
	if err != nil {
		return nil, err
	}
	return rewriteTemplcImports(out)
}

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
