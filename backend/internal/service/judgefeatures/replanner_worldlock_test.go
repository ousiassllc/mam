package judgefeatures_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/judgefeature"
)

// worldRig is a rig whose following Shot shows a Character; the Agent proposes to change what it wears.
func worldRig(t *testing.T) (*rig, func()) {
	t.Helper()
	r := newRig(t)
	r.model.answer = `{"summary":"服が青","edits":[{"shot":1,"field":"spec.character","value":{"id":"c1","wardrobe":"blue shirt"}},
		{"shot":1,"field":"objective","value":"青いコップを持つ"}]}`
	r.exec(`INSERT INTO character (id, project_id, name, wardrobe) VALUES ('c1', 'p', 'Aoi', 'red shirt')`)
	r.exec(`UPDATE shot SET shot_spec = '{"shot_objective":"A holds a cup","duration":"3.0s","camera":{"framing":"medium"},"lighting":{},"continuity":{},"character":{"id":"c1","wardrobe":"red shirt"}}' WHERE id = 's2'`)
	r.set(judgefeature.Features{Replan: true})
	r.exec(`UPDATE shot SET selected_take_id = 't1' WHERE id = 's1'`)
	return r, func() {
		r.exec(`INSERT INTO lock (id, project_id, target_type, target_id, parameter_name, mode) VALUES ('wl', 'p', 'character', 'c1', 'wardrobe', 'lock')`)
	}
}

func (r *rig) wardrobe() (w string) {
	r.t.Helper()
	require.NoError(r.t, r.db.Reader().QueryRow(`SELECT json_extract(shot_spec, '$.character.wardrobe') FROM shot WHERE id = 's2'`).Scan(&w))
	return w
}

func TestReplan_DoesNotProposeToChangeALockedWorldStateAttribute(t *testing.T) {
	ctx := context.Background()
	r, lock := worldRig(t)
	lock()

	r.replanner.Scan(ctx)

	require.Len(t, r.cards, 1)
	assert.NotContains(t, r.cards[0].Content, "blue shirt")
	assert.Contains(t, r.model.prompt, `character "Aoi": wardrobe`)
}

func TestReplan_ApprovalKeepsAWorldStateAttributeLockedAfterTheProposal(t *testing.T) {
	ctx := context.Background()
	r, lock := worldRig(t)
	r.replanner.Scan(ctx)
	require.Contains(t, r.cards[0].Content, "blue shirt")
	lock()

	answer, err := r.replanner.Settle(ctx, r.cards[0].RefID, true)

	require.NoError(t, err)
	assert.Contains(t, answer, "未反映")
	assert.Equal(t, "red shirt", r.wardrobe())
}
