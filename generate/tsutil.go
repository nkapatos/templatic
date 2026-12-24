package generate

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"

	parser "github.com/a-h/templ/parser/v2"
	"github.com/nkapatos/templatic/internal/markup"
)

func componentName(comp *parser.HTMLTemplate) string {
	value := comp.Expression.Value
	value = strings.TrimPrefix(value, "templ")
	value = strings.TrimSpace(value)
	if idx := strings.IndexFunc(value, func(r rune) bool {
		return r == '(' || r == '[' || r == ' ' || r == '\t'
	}); idx >= 0 {
		value = value[:idx]
	}
	return value
}

// tsString is s as a TS string literal; JSON strings are valid JS literals (invalid UTF-8 becomes U+FFFD).
func tsString(s string) string {
	b, err := json.Marshal(s, jsontext.AllowInvalidUTF8(true))
	if err != nil {
		panic(err)
	}
	return string(b)
}

func writeGenerated(path, content string) error {
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return writeAtomic(path, []byte(content))
}

func pascal(s string) string {
	parts := strings.Split(s, "-")
	var sb strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		markup.WriteStrings(&sb, strings.ToUpper(part[:1]), part[1:])
	}
	return sb.String()
}
