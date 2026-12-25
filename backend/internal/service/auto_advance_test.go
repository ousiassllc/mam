package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service"
)

// Issue #1323: what an AUTO Project goes on with after the user's answer.

// escalate posts the Repair Escalation of the Shot and returns its card.
func (f genFixture) escalate(t *testing.T) domain.ThreadMessage {
	t.Helper()
	require.NoError(t, f.svc.Chat.RaiseEscalation(context.Background(), f.projectID, "Repair を止めました", []string{domain.OptionAdoptBestTake}, f.shotID))
	thread := f.thread(t, f.projectID)
	for i := len(thread) - 1; i >= 0; i-- {
		if thread[i].Kind == domain.KindEscalation {
			return thread[i]
		}
	}
	t.Fatal("no Escalation card")
	return domain.ThreadMessage{}
}

func TestPostMessage_AdoptingTheBestTakeOnARepairEscalationSelectsTheAIPickAndGoesOn(t *testing.T) {
	for name, reply := range map[string]string{
		"button": domain.OptionAdoptBestTake,
		"words":  "一番良いテイクを採用してください。",
	} {
		t.Run(name, func(t *testing.T) {
			f := autoFixture(t)
			var pick string
			require.NoError(t, f.query(t, `SELECT t.id FROM take t JOIN prompt_version pv ON pv.id = t.prompt_version_id WHERE pv.shot_id = ? ORDER BY t.rowid LIMIT 1`, f.shotID).Scan(&pick))
			f.execSQL(t, `UPDATE take SET status = 'candidate'`)
			f.execSQL(t, `UPDATE take SET status = 'ai_pick' WHERE id = ?`, pick)
			f.execSQL(t, `UPDATE shot SET selected_take_id = NULL`)
			card := f.escalate(t)

			ws, err := f.svc.Chat.PostMessage(context.Background(), f.projectID, service.PostMessageInput{Content: reply, ReplyToMessageID: card.ID})

			require.NoError(t, err)
			assert.Contains(t, ws.Messages[len(ws.Messages)-1].Content, "実行しました")
			assert.Equal(t, 1, f.count(t, `SELECT COUNT(*) FROM shot WHERE id = ? AND selected_take_id = ?`, f.shotID, pick))
			require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, domain.StateAudio, f.state(c)) }, 15*time.Second, 10*time.Millisecond, "Rough Cut and Editor Judge follow")
			f.waitEditingIdle(t)
		})
	}
}

func TestPostMessage_AdoptingTheBestTakeWithoutAnAIPickSaysWhyAndKeepsTheCard(t *testing.T) {
	f := autoFixture(t)
	f.execSQL(t, `UPDATE take SET status = 'candidate'`)
	f.execSQL(t, `UPDATE shot SET selected_take_id = NULL`)
	card := f.escalate(t)
	in := service.PostMessageInput{Content: domain.OptionAdoptBestTake, ReplyToMessageID: card.ID}

	_, err := f.svc.Chat.PostMessage(context.Background(), f.projectID, in)

	var invalid *service.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.Contains(t, invalid.Message, "AI Pick")
	assert.Equal(t, domain.StateAwaitingApproval, f.state(t))
	_, err = f.svc.Chat.PostMessage(context.Background(), f.projectID, in)
	assert.ErrorAs(t, err, &invalid, "the card can still be answered")
}

// silentSpeech is an ElevenLabs with its key: the Project of the test has no line to speak.
type silentSpeech struct{ noKeySpeech }

func (silentSpeech) CheckKey() error { return nil }

func TestAdvanceAuto_ApprovingTheFinalCardExportsTheVideoOnce(t *testing.T) {
	for name, approve := range map[string]func(f genFixture, card string) error{
		"button": func(f genFixture, card string) error {
			_, _, err := f.svc.Chat.RespondApproval(context.Background(), f.projectID, card, service.DecisionApprove, "")
			return err
		},
		"words": func(f genFixture, card string) error {
			_, err := f.svc.Chat.PostMessage(context.Background(), f.projectID, service.PostMessageInput{Content: "OK", ReplyToMessageID: card})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) { approvedFinalIsExportedOnce(t, approve) })
	}
}

// An approval stored before (an older version of the app, an imported Project, a restart) starts no export by itself.
func TestAdvanceAuto_AFinalCardApprovedEarlierDoesNotExport(t *testing.T) {
	approvedFinalIsExportedOnce(t, func(f genFixture, card string) error {
		f.execSQL(t, `UPDATE chat_message SET approval_status = 'approved' WHERE id = ?`, card)
		f.execSQL(t, `UPDATE project SET state = 'READY' WHERE id = ?`, f.projectID)
		f.svc.Editor.ResumeEditing()
		f.waitEditingIdle(t)
		assert.Zero(t, f.count(t, `SELECT COUNT(*) FROM export`))
		assert.Equal(t, domain.StateReady, f.state(t))
		// the video is still exported by the user
		_, err := f.svc.Editor.Export(context.Background(), f.projectID, service.ExportInput{})
		return err
	})
}

func approvedFinalIsExportedOnce(t *testing.T, approve func(f genFixture, card string) error) {
	t.Helper()
	f := newGenFixtureWithDeps(t, true, func(string) (uint64, error) { return 1 << 40, nil }, func(d *service.Deps) {
		useStubMedia(t)(d)
		d.Audio = audiodirector.Providers{Speech: silentSpeech{}}
	})
	f.llm.extractor = extractAnswer
	f.llm.editor = `{"verdict":"pass","findings":[]}`
	f.llm.audio = `{"scenes":[{"index":1,"emotion":"calm","bgm":"soft piano","ambience":"street","effects":[]}]}`
	f.buildReferencePack(t)
	f.generateAndWait(t, f.shotID, 2)
	f.execSQL(t, `UPDATE project SET mode = 'auto', production_template = 'drama', confirmation_level = 'custom_check', custom_checkpoints = '["final"]', state = 'VISUAL_DESIGN' WHERE id = ?`, f.projectID)
	f.selectTakeOf(t, f.shotID)
	f.waitEditingIdle(t)
	require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, domain.StateAwaitingApproval, f.state(c)) }, 15*time.Second, 10*time.Millisecond, "the Final card is posted")
	f.waitEditingIdle(t)
	assert.Zero(t, f.count(t, `SELECT COUNT(*) FROM export`), "nothing is exported before the approval")
	var card string
	require.NoError(t, f.query(t, `SELECT id FROM chat_message WHERE kind = 'approval' AND approval_status = 'pending'`).Scan(&card))

	require.NoError(t, approve(f, card))

	require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, domain.StateExported, f.state(c)) }, 15*time.Second, 10*time.Millisecond)
	f.svc.Editor.ResumeEditing()
	f.waitEditingIdle(t)
	assert.Equal(t, 1, f.count(t, `SELECT COUNT(*) FROM export`))
}
