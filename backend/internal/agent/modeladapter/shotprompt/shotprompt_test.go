package shotprompt_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/shotprompt"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func TestDescribe_EveryClipForbidsDrawnTextAndKeepsTheSafeAreaClear(t *testing.T) {
	_, constraints, avoid := shotprompt.Describe(domain.ShotSpec{ShotObjective: "A bottle"}, 4, false)

	assert.Contains(t, constraints, textel.NoTextDirective)
	assert.Contains(t, constraints, textel.SafeAreaDirective)
	assert.Contains(t, avoid, "captions")
}
