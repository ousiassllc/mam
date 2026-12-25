package approvalack_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/approvalack"
)

func TestAsksBestTake(t *testing.T) {
	for _, reply := range []string{
		domain.OptionAdoptBestTake, "最も良いテイクを採用して。", "一番いい Take を使ってください", "AI Pick を採用します", "では、ベストテイクでお願いします",
	} {
		assert.True(t, approvalack.AsksBestTake(reply), reply)
	}
	for _, reply := range []string{
		"最も良い Take を採用しないで", "一番良いテイクはどれ？", "AI Pick を採用する前に作り直して", "このまま進めて", "最も良い Take を採用してから色を直して",
	} {
		assert.False(t, approvalack.AsksBestTake(reply), reply)
	}
}
