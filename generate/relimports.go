package generate

import "regexp"

// Relative imports in component scripts and styles are rebased to the generated component tree.
var (
	jsRelImport  = regexp.MustCompile(`(\bfrom\s*|\bimport\s*\(?\s*)(["'])(\.{1,2}/[^"'\n]*)(["'])`)
	cssRelImport = regexp.MustCompile(`(@import\s+(?:url\(\s*)?|url\(\s*)(["']?)(\.{1,2}/[^"')\s]*)(["']?)`)
)
