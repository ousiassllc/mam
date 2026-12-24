package takeaction_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/takeaction"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestCheckJudge_NeedsAVideoNoRunInFlightAndAShotThatIsNotBusy(t *testing.T) {
	take := domain.Take{ID: "t", FilePath: "a.mp4"}
	assert.Equal(t, takeaction.JudgeAllowed, takeaction.CheckJudge(take, false, domain.ShotPlanning))
	assert.Equal(t, takeaction.JudgeAllowed, takeaction.CheckJudge(take, false, domain.ShotJudging), "JUDGING is not busy")
	assert.Equal(t, takeaction.JudgeNoVideo, takeaction.CheckJudge(domain.Take{ID: "t"}, false, domain.ShotPlanning))
	assert.Equal(t, takeaction.JudgePending, takeaction.CheckJudge(take, true, domain.ShotPlanning))
	assert.Equal(t, takeaction.JudgeBusy, takeaction.CheckJudge(take, false, domain.ShotGenerating))
	assert.Equal(t, takeaction.JudgeBusy, takeaction.CheckJudge(take, false, domain.ShotRepairing))
}
