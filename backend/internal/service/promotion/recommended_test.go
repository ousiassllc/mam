package promotion

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/repository/draftrepo"
)

// The user's choice wins over the Judge; without one the Judge's best draft is promoted. A Take of the time before drafts (no stage) is never picked.
func TestRecommended_TheSelectedDraftElseTheJudgesBest(t *testing.T) {
	take := func(id string, score float64) domain.TakeInfo {
		return domain.TakeInfo{
			Take:    domain.Take{ID: id, Status: domain.TakeCandidate, FilePath: id + ".mp4"},
			Scores:  &domain.TakeScores{Product: score, Acting: score, Camera: score, Continuity: score},
			Verdict: domain.JudgePass,
		}
	}
	isDraft := draftrepo.Record{Mark: draft.Mark{Stage: draft.StageDraft}}
	records := map[string]draftrepo.Record{"a": isDraft, "b": isDraft, "old": {}}
	takes := []domain.TakeInfo{take("old", 100), take("a", 60), take("b", 90)}

	assert.Equal(t, "b", recommended(takes, records), "the Judge's best draft, not the better Take without a stage")
	takes[1].Adopted = true
	assert.Equal(t, "a", recommended(takes, records), "the user's Selected draft")
	takes[1].Status = domain.TakeRejected
	takes[1].Adopted = false
	assert.Equal(t, "b", recommended(takes, records))
	assert.Empty(t, recommended(takes[:1], records))
}
