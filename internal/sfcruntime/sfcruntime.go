// Package sfcruntime embeds the browser bootstrap for templatic single-file
// components. The generate pass writes it into the app's .templatic/runtime
// directory, where templatic's esbuild pipeline bundles it as the boot entry.
package sfcruntime

import _ "embed"

//go:embed boot.ts
var Boot []byte
