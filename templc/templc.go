// Package templc is the public façade over templ for templatic .templc components.
// Generated .templc Go and app code import this package; it delegates to
// templatic's templ façade, which wraps templ.
package templc

import (
	"bytes"
	"context"
	"html/template"
	"io"
	"net/http"

	ahtempl "github.com/nkapatos/templatic/templ"
)

const (
	FailedSanitizationAttributeName = ahtempl.FailedSanitizationAttributeName
	FailedSanitizationJS            = ahtempl.FailedSanitizationJS
	FailedSanitizationURL           = ahtempl.FailedSanitizationURL
)

var NopComponent = ahtempl.NopComponent

type (
	Attributer                            = ahtempl.Attributer
	Attributes                            = ahtempl.Attributes
	CSSClass                              = ahtempl.CSSClass
	CSSClasses                            = ahtempl.CSSClasses
	CSSHandler                            = ahtempl.CSSHandler
	CSSMiddleware                         = ahtempl.CSSMiddleware
	Component                             = ahtempl.Component
	ComponentCSSClass                     = ahtempl.ComponentCSSClass
	ComponentFunc                         = ahtempl.ComponentFunc
	ComponentHandler                      = ahtempl.ComponentHandler
	ComponentScript                       = ahtempl.ComponentScript
	ConstantCSSClass                      = ahtempl.ConstantCSSClass
	Error                                 = ahtempl.Error
	FlushComponent                        = ahtempl.FlushComponent
	FragmentContext                       = ahtempl.FragmentContext
	JSExpression                          = ahtempl.JSExpression
	JSONScriptElement                     = ahtempl.JSONScriptElement
	KeyValue[TKey comparable, TValue any] = ahtempl.KeyValue[TKey, TValue]
	OnceHandle                            = ahtempl.OnceHandle
	OnceOpt                               = ahtempl.OnceOpt
	OrderedAttributes                     = ahtempl.OrderedAttributes
	SafeCSS                               = ahtempl.SafeCSS
	SafeCSSProperty                       = ahtempl.SafeCSSProperty
	SafeURL                               = ahtempl.SafeURL
)

func Bool(value bool) bool { return ahtempl.Bool(value) }

func CSSID(name string, css string) string { return ahtempl.CSSID(name, css) }

func Class(name string) CSSClass { return ahtempl.Class(name) }

func Classes(classes ...any) CSSClasses { return ahtempl.Classes(classes...) }

func ClearChildren(ctx context.Context) context.Context { return ahtempl.ClearChildren(ctx) }

func EscapeString[T ~string](s T) string { return ahtempl.EscapeString(s) }

func Flush() FlushComponent { return ahtempl.Flush() }

func Fragment(id any) Component { return ahtempl.Fragment(id) }

func FromGoHTML(t *template.Template, data any) Component { return ahtempl.FromGoHTML(t, data) }

func GetBuffer() *bytes.Buffer { return ahtempl.GetBuffer() }

func GetChildren(ctx context.Context) Component { return ahtempl.GetChildren(ctx) }

func GetNonce(ctx context.Context) (nonce string) { return ahtempl.GetNonce(ctx) }

func Handler(c Component, options ...func(*ComponentHandler)) *ComponentHandler {
	return ahtempl.Handler(c, options...)
}

func InitializeContext(ctx context.Context) context.Context {
	return ahtempl.InitializeContext(ctx)
}

func InitializeDocumentContext(ctx context.Context) context.Context {
	return ahtempl.InitializeDocumentContext(ctx)
}

func JSONScript(id string, data any) JSONScriptElement { return ahtempl.JSONScript(id, data) }

func JSONString(v any) (string, error) { return ahtempl.JSONString(v) }

type stringable interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr |
		~float32 | ~float64 |
		~complex64 | ~complex128 |
		~string | ~bool
}

func Join(components ...Component) Component { return ahtempl.Join(components...) }

func JoinStringErrs[T stringable](s T, errs ...error) (string, error) {
	return ahtempl.JoinStringErrs(s, errs...)
}

func JSFuncCall[T ~string](functionName T, args ...any) ComponentScript {
	return ahtempl.JSFuncCall(functionName, args...)
}

func JSUnsafeFuncCall[T ~string](js T) ComponentScript {
	return ahtempl.JSUnsafeFuncCall(js)
}

func KV[TKey comparable, TValue any](key TKey, value TValue) KeyValue[TKey, TValue] {
	return ahtempl.KV(key, value)
}

func NewCSSHandler(classes ...CSSClass) CSSHandler { return ahtempl.NewCSSHandler(classes...) }

func NewCSSMiddleware(next http.Handler, classes ...CSSClass) CSSMiddleware {
	return ahtempl.NewCSSMiddleware(next, classes...)
}

func NewOnceHandle(opts ...OnceOpt) *OnceHandle { return ahtempl.NewOnceHandle(opts...) }

func Raw[T ~string](html T, errs ...error) Component { return ahtempl.Raw(html, errs...) }

func ReleaseBuffer(b *bytes.Buffer) { ahtempl.ReleaseBuffer(b) }

func RenderCSSItems(ctx context.Context, w io.Writer, classes ...any) (err error) {
	return ahtempl.RenderCSSItems(ctx, w, classes...)
}

func RenderFragments(ctx context.Context, w io.Writer, c Component, ids ...any) error {
	return ahtempl.RenderFragments(ctx, w, c, ids...)
}

func RenderScriptItems(ctx context.Context, w io.Writer, scripts ...ComponentScript) (err error) {
	return ahtempl.RenderScriptItems(ctx, w, scripts...)
}

func SafeClass(name string) CSSClass { return ahtempl.SafeClass(name) }

func SafeScript(functionName string, params ...any) string {
	return ahtempl.SafeScript(functionName, params...)
}

func SafeScriptInline(functionName string, params ...any) string {
	return ahtempl.SafeScriptInline(functionName, params...)
}

func SanitizeCSS[T ~string](property string, value T) SafeCSS {
	return ahtempl.SanitizeCSS(property, value)
}

func ToGoHTML(ctx context.Context, c Component) (s template.HTML, err error) {
	return ahtempl.ToGoHTML(ctx, c)
}

func URL(s string) SafeURL { return ahtempl.URL(s) }

func Version() string { return ahtempl.Version() }

func WithChildren(ctx context.Context, children Component) context.Context {
	return ahtempl.WithChildren(ctx, children)
}

func WithComponent(c Component) OnceOpt { return ahtempl.WithComponent(c) }

func WithContentType(contentType string) func(*ComponentHandler) {
	return ahtempl.WithContentType(contentType)
}

func WithErrorHandler(eh func(r *http.Request, err error) http.Handler) func(*ComponentHandler) {
	return ahtempl.WithErrorHandler(eh)
}

func WithFragments(ids ...any) func(*ComponentHandler) { return ahtempl.WithFragments(ids...) }

func WithNonce(ctx context.Context, nonce string) context.Context {
	return ahtempl.WithNonce(ctx, nonce)
}

func WithStatus(status int) func(*ComponentHandler) { return ahtempl.WithStatus(status) }

func WithStreaming() func(*ComponentHandler) { return ahtempl.WithStreaming() }

func WriteWatchModeString(w io.Writer, lineNum int) error {
	return ahtempl.WriteWatchModeString(w, lineNum)
}
