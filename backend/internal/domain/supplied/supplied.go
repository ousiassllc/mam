// Package supplied is how a Project treats the photos the client supplied (the image assets of the Creative Brief, spec/spec.md §10.2).
package supplied

// Mode says what a Reference Pack does with a supplied photo of the product.
type Mode string

const (
	// ModeStrict (the default) uses the supplied photo itself as the Product Reference.
	ModeStrict Mode = "strict"
	// ModeArrange generates the Product Reference anew, based on the supplied photo.
	ModeArrange Mode = "arrange"
)

// Modes lists the modes in display order.
func Modes() []Mode { return []Mode{ModeStrict, ModeArrange} }

// Valid reports whether m is a known mode.
func (m Mode) Valid() bool { return m == ModeStrict || m == ModeArrange }

// Label is the display name of the mode.
func (m Mode) Label() string {
	if m == ModeArrange {
		return "アレンジ"
	}
	return "厳格"
}

// Description says what the mode does with the supplied photo of the product.
func (m Mode) Description() string {
	if m == ModeArrange {
		return "支給写真をベースに、商品参照を生成し直します（イメージ映像・コンセプト提案向け）。"
	}
	return "支給写真をそのまま商品参照に使います（商品 CM・ブランド案件向け）。"
}
