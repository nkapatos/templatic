// Package runtime is templatic's public façade over templ's generated-code
// runtime, so generated Go depends on templatic rather than templ directly.
package runtime

import (
	"context"
	"io"
	"strings"

	ahtempl "github.com/nkapatos/templatic/templ"
	templruntime "github.com/nkapatos/templatic/templ/runtime"
)

var (
	DefaultBufferSize                         = templruntime.DefaultBufferSize
	ErrInvalidStyleAttributeFunctionSignature = templruntime.ErrInvalidStyleAttributeFunctionSignature
	TemplUnsupportedStyleAttributeValue       = templruntime.TemplUnsupportedStyleAttributeValue
)

type (
	Buffer                  = templruntime.Buffer
	GeneratedComponentInput = templruntime.GeneratedComponentInput
	SrcdocExpression[T any] = templruntime.SrcdocExpression[T]
	StringLoader            = templruntime.StringLoader
)

type attributeValue interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr |
		~float32 | ~float64 |
		~complex64 | ~complex128 |
		~string | ~bool |
		ahtempl.ComponentScript
}

type AttributeExpression[T attributeValue] = templruntime.AttributeExpression[T]

func GeneratedTemplate(f func(GeneratedComponentInput) error) ahtempl.Component {
	return templruntime.GeneratedTemplate(f)
}

func GetBuffer(w io.Writer) (b *Buffer, existing bool) { return templruntime.GetBuffer(w) }

func GetBuilder() (sb strings.Builder) { return templruntime.GetBuilder() }

func GetDevModeTextFileName(templFileName string) string {
	return templruntime.GetDevModeTextFileName(templFileName)
}

func NewAttributeExpression[T attributeValue](v T, errs ...error) AttributeExpression[T] {
	return templruntime.NewAttributeExpression(v, errs...)
}

func NewSrcdocExpression[T any](v T, errs ...error) SrcdocExpression[T] {
	return templruntime.NewSrcdocExpression(v, errs...)
}

func NewStringLoader(devModeWatchRootPath string) *StringLoader {
	return templruntime.NewStringLoader(devModeWatchRootPath)
}

func ReleaseBuffer(w io.Writer) (err error) { return templruntime.ReleaseBuffer(w) }

func RenderAttributes(ctx context.Context, w io.Writer, scriptWriter io.Writer, elementName string, attributes ahtempl.Attributer) (err error) {
	return templruntime.RenderAttributes(ctx, w, scriptWriter, elementName, attributes)
}

func SanitizeAttributeName(name string) string { return templruntime.SanitizeAttributeName(name) }

func SanitizeStyleAttributeValues(values ...any) (string, error) {
	return templruntime.SanitizeStyleAttributeValues(values...)
}

func ScriptContentInsideRegexp[T any](v T, errs ...error) (string, error) {
	return templruntime.ScriptContentInsideRegexp(v, errs...)
}

func ScriptContentInsideStringLiteral[T any](v T, errs ...error) (string, error) {
	return templruntime.ScriptContentInsideStringLiteral(v, errs...)
}

func ScriptContentInsideTemplateLiteral[T any](v T, errs ...error) (string, error) {
	return templruntime.ScriptContentInsideTemplateLiteral(v, errs...)
}

func ScriptContentOutsideStringLiteral[T any](v T, errs ...error) (string, error) {
	return templruntime.ScriptContentOutsideStringLiteral(v, errs...)
}

func WriteString(w io.Writer, index int, s string) (err error) {
	return templruntime.WriteString(w, index, s)
}
