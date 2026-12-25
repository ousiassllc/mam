// Package rich draws the texts of a cut into images: rounded badges, outlines and shadows that drawtext cannot draw.
package rich

import (
	"errors"
	"fmt"
	"os"
	"unicode"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Fonts are the font files to draw with, the preferred one first. TrueType / OpenType files and collections (their
// first font) are read.
type Fonts struct {
	Regular []string
	// Bold are tried before Regular for bold labels.
	Bold []string
}

// ErrNoGlyphs reports that none of the fonts can draw every character of a text.
var ErrNoGlyphs = errors.New("no font draws every character of the text")

// open returns the first font that draws every character of text, and closes its file with done. The file is read as
// its tables are needed, so that a large collection is not loaded as a whole.
func (f Fonts) open(text string, bold bool) (font *sfnt.Font, done func(), err error) {
	files := f.Regular
	if bold {
		files = append(append([]string{}, f.Bold...), f.Regular...)
	}
	var reasons []error
	for _, path := range files {
		file, err := os.Open(path) // #nosec G304 -- a font file of the fixed list of the system
		if err != nil {
			continue // not installed
		}
		font, err := parse(file, text)
		if err == nil {
			return font, func() { _ = file.Close() }, nil
		}
		_ = file.Close()
		reasons = append(reasons, fmt.Errorf("%s: %w", path, err))
	}
	return nil, nil, errors.Join(append([]error{ErrNoGlyphs}, reasons...)...)
}

func parse(file *os.File, text string) (*sfnt.Font, error) {
	collection, err := sfnt.ParseCollectionReaderAt(file)
	if err != nil {
		return nil, err
	}
	font, err := collection.Font(0)
	if err != nil {
		return nil, err
	}
	return font, covers(font, text)
}

// covers reports why font does not draw every character of text: a missing glyph, or an outline that cannot be read.
func covers(font *sfnt.Font, text string) error {
	var buf sfnt.Buffer
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		glyph, err := font.GlyphIndex(&buf, r)
		if err != nil {
			return err
		}
		if glyph == 0 {
			return fmt.Errorf("no glyph for %q", r)
		}
		outline, err := font.LoadGlyph(&buf, glyph, fixed.I(64), nil)
		if err != nil {
			return fmt.Errorf("glyph of %q: %w", r, err)
		}
		if len(outline) == 0 {
			return fmt.Errorf("empty glyph for %q", r)
		}
	}
	return nil
}
