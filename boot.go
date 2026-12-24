package templatic

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"strings"

	"github.com/nkapatos/templatic/templ"

	"github.com/nkapatos/templatic/internal/markup"
	"github.com/nkapatos/templatic/internal/pagestate"
)

// BootOptions configures Boot.
type BootOptions struct {
	// Live is the world's mount base, e.g. "/live"; empty disables the live connection.
	Live string
	// Assets is the URL base of the generated bundles, e.g. "/_templatic".
	Assets string
	// Manifest overrides the manifest from the request context.
	Manifest *Manifest
	// Prefetch enables Speculation Rules prefetching of same-origin links;
	// browsers without Speculation Rules ignore it and there is no fallback.
	Prefetch bool
	// Token is the page identity from world.PageToken; empty under WithPageTokens.
	Token string
}

// Boot emits the generated page module and its config, when the page has a script.
func Boot(o BootOptions) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {

		nonce := ""
		if n := templ.GetNonce(ctx); n != "" {
			nonce = ` nonce="` + markup.EscapeAttr(n) + `"`
		}
		if o.Prefetch {
			if err := markup.WriteStrings(w, `<script type="speculationrules"`, nonce, `>{"prefetch":[{"where":{"href_matches":"/*"},"eagerness":"moderate"}]}</script>`); err != nil {
				return err
			}
		}
		m := o.Manifest
		if m == nil {
			m = pagestate.Manifest(ctx)
		}
		mod := pageModule(ctx, m)
		if mod.File == "" {
			return nil
		}
		base := strings.TrimSuffix(o.Live, "/")
		cfg := struct {
			Stream   string `json:"stream"`
			Commands string `json:"commands"`
			Token    string `json:"token,omitempty"`
		}{Stream: base + "/stream", Commands: base + "/commands"}
		if o.Live != "" {
			cfg.Token = o.Token
			if cfg.Token == "" {
				cfg.Token = PageToken(ctx)
			}
		}
		if _, err := io.WriteString(w, `<script type="application/tc-config">`); err != nil {
			return err
		}
		if err := json.MarshalWrite(w, cfg, jsontext.EscapeForHTML(true)); err != nil {
			return err
		}
		_, err := fmt.Fprintf(w, `</script><script type="module" src=%q%s></script>`,
			templ.EscapeString(strings.TrimSuffix(o.Assets, "/")+"/"+mod.File), nonce)
		return err
	})
}

func pageModule(ctx context.Context, m *Manifest) ManifestModule {
	if page := pagestate.Page(ctx); page != "" && m != nil {
		return m.Modules["pages/"+page]
	}
	return ManifestModule{}
}
