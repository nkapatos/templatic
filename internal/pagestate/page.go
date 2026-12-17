package pagestate

import "context"

type pageKey struct{}

// WithPage returns ctx carrying the page entry id whose assets the document should use.
func WithPage(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, pageKey{}, id)
}

// Page returns the page entry id installed by generated page Go, or "".
func Page(ctx context.Context) string {
	id, _ := ctx.Value(pageKey{}).(string)
	return id
}
