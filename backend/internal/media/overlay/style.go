package overlay

import (
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// textStyle is the look of the caption and of body texts.
const textStyle = "fontcolor=white:borderw=2:bordercolor=black@0.8:box=1:boxcolor=black@0.4"

// roleStyle is the look of a text element (textel gives the size of its font and of the margin of its box): a PR mark
// is a faint label, a product name large lettering without a box, a price a red badge and a call to action a yellow
// button.
func roleStyle(role textel.Role, size int) string {
	switch role {
	case textel.RolePR:
		return "fontcolor=white@0.85:box=1:boxcolor=black@0.35"
	case textel.RoleProductName:
		shadow := max(size/20, 1)
		return fmt.Sprintf("fontcolor=white:borderw=%d:bordercolor=black@0.85:shadowcolor=black@0.6:shadowx=%d:shadowy=%d",
			max(size/24, 2), shadow, shadow)
	case textel.RolePrice:
		return "fontcolor=white:box=1:boxcolor=0xD7263D"
	case textel.RoleCTA:
		return "fontcolor=0x111111:box=1:boxcolor=0xFFC400"
	}
	return textStyle
}
