package judgeguard_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/service/judgeguard"
)

type approvals struct{ summary string }

func (a *approvals) RequireApproval(_ context.Context, _ string, _ domain.Checkpoint, summary, _ string) error {
	a.summary = summary
	return nil
}

func TestAsk_PutsTheCardUpOnceTheJudgeFailsTheSameClipThreeTimes(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	require.NoError(t, db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project (id, mode, confirmation_level, production_template, quality_policy) VALUES ('p', 'auto', 'full_auto', 'product_cm', 'balanced')`)
		return err
	}))
	editors := repository.NewEditorRepository(db)
	guard := judgeguard.New(db, repository.NewPolicyRepository(db), nil)
	// judge saves a new version of the timeline, as an edit does, with its verdict, and returns the card.
	judge := func(verdict domain.EditorVerdict, clip int, issue string) string {
		ver, err := editors.SaveEditTimeline(ctx, "p", "", "", domain.EditTimeline{Clips: []domain.EditClip{{ShotID: "s", TakeID: "t", Out: 4}}})
		require.NoError(t, err)
		res, err := editors.SaveEditorJudge(ctx, ver.ID, verdict, []domain.EditorFinding{{ClipIndex: clip, Issue: issue, Action: "直す"}})
		require.NoError(t, err)
		chat := &approvals{}
		held, err := guard.Ask(ctx, chat, ver, res)
		require.NoError(t, err)
		assert.Equal(t, chat.summary != "", held)
		return chat.summary
	}

	assert.Empty(t, judge(domain.EditorReEdit, 1, "短い"))
	assert.Empty(t, judge(domain.EditorReEdit, 1, "巻き戻りに見える"))
	card := judge(domain.EditorReEdit, 1, "尺が足りない")
	assert.Contains(t, card, "音声制作に進みますか")
	assert.Contains(t, card, "尺が足りない")

	assert.Empty(t, judge(domain.EditorPass, 0, ""))
	assert.Empty(t, judge(domain.EditorReEdit, 1, "a"), "a PASS starts the count over")
	assert.Empty(t, judge(domain.EditorReEdit, 1, "b"))
	assert.Empty(t, judge(domain.EditorReEdit, 2, "c"), "three failures about different clips are progress, not a loop")
}

func TestSave_ShortensTheAdditionalShotToTheLongestClipOfTheModel(t *testing.T) {
	ctx := context.Background()
	db := testdb.Open(t)
	require.NoError(t, db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project (id, mode, confirmation_level, production_template, quality_policy) VALUES ('p', 'auto', 'full_auto', 'product_cm', 'balanced')`)
		return err
	}))
	ver, err := repository.NewEditorRepository(db).SaveEditTimeline(ctx, "p", "", "", domain.EditTimeline{Clips: []domain.EditClip{{ShotID: "s", TakeID: "t", Out: 4}}})
	require.NoError(t, err)
	guard := judgeguard.New(db, nil, func(context.Context, string) (float64, error) { return 5, nil })

	res, err := guard.Save(ctx, "p", ver.ID, domain.EditorNeedShot,
		[]domain.EditorFinding{{Need: &domain.ShotNeed{DurationSeconds: 8}}, {Need: &domain.ShotNeed{DurationSeconds: 1.5}}, {}})
	require.NoError(t, err)
	assert.Equal(t, 5.0, res.Findings[0].Need.DurationSeconds)
	assert.Equal(t, 1.5, res.Findings[1].Need.DurationSeconds)
}
