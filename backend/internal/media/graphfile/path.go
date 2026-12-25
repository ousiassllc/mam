package graphfile

import (
	"path/filepath"
	"strings"
)

// QuotedPath is path as a quoted value of a filter option. The graph parser and then the option parser read it: the
// colon of a Windows drive letter is escaped for the second, and a quote leaves the quotes of the first to be escaped
// for both.
func QuotedPath(path string) string {
	p := filepath.ToSlash(path)
	p = strings.ReplaceAll(p, `\`, `\\`)
	p = strings.ReplaceAll(p, `:`, `\:`)
	p = strings.ReplaceAll(p, `'`, `'\\\''`)
	return "'" + p + "'"
}
