// Package page is the document every page renders in, its navigation and
// the theme the server paints from a cookie.
package page

// The class lists of a hooked <details> menu, shared by the header and the
// features that render one.
const (
	SummaryClass  = "cursor-pointer list-none rounded-md border border-slate-300 px-3 py-1 text-sm dark:border-slate-600 [&::-webkit-details-marker]:hidden"
	MenuClass     = "absolute z-10 mt-1 min-w-40 rounded-md border border-slate-200 bg-white py-2 shadow-lg dark:border-slate-700 dark:bg-slate-800"
	MenuItemClass = "block px-3 py-1 hover:bg-slate-100 dark:hover:bg-slate-700"
)
