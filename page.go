package templatic

import (
	"context"

	"github.com/nkapatos/templatic/internal/pagestate"
)

// UsePage marks ctx with the generated page entry whose assets this render uses.
// It is called by generator-emitted page component code.
func UsePage(ctx context.Context, id string) context.Context {
	return pagestate.WithPage(ctx, id)
}
