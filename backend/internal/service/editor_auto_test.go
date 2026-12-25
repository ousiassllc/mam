package service_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

// noKeySpeech is an ElevenLabs without its API key.
type noKeySpeech struct{}

func (noKeySpeech) Synthesize(context.Context, domain.VoiceLine) (audiodirector.Speech, error) {
	return audiodirector.Speech{}, audiodirector.ErrNoAPIKey
}

const autoStopNotice = "自動の編集工程が止まりました"

func (f genFixture) countNotices(t testenv.TestingT) int {
	t.Helper()
	n := 0
	for _, m := range f.thread(t, f.projectID) {
		if m.Kind == domain.KindText && m.Role == domain.RoleAssistant && strings.Contains(m.Content, autoStopNotice) {
			n++
		}
	}
	return n
}

// autoAudioFixture is an AUTO Project whose Rough Cut passed the Editor Judge and waits in AUDIO
// for audio that cannot be made: the ElevenLabs key is not set.
func autoAudioFixture(t *testing.T) genFixture {
	t.Helper()
	f := autoFixture(t)
	f.selectTakeOf(t, f.shotID) // the last Selected Take starts the chain: Rough Cut, Editor Judge, audio
	require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, 1, f.countNotices(c)) }, 15*time.Second, 10*time.Millisecond, "the stage that cannot run is announced")
	require.Equal(t, domain.StateAudio, f.state(t))
	return f
}

// autoFixture is an AUTO Project at FULL AUTO whose only Shot has its Takes but no Selected Take, with
// the ElevenLabs key missing.
func autoFixture(t *testing.T) genFixture {
	t.Helper()
	f := newGenFixtureWithDeps(t, true, func(string) (uint64, error) { return 1 << 40, nil }, func(d *service.Deps) {
		useStubMedia(t)(d)
		d.Audio = audiodirector.Providers{Speech: noKeySpeech{}}
	})
	f.llm.extractor = extractAnswer
	f.llm.editor = `{"verdict":"pass","findings":[]}`
	f.buildReferencePack(t)
	f.generateAndWait(t, f.shotID, 2)
	f.execSQL(t, `UPDATE project SET mode = 'auto', production_template = 'drama', confirmation_level = 'full_auto', state = 'VISUAL_DESIGN' WHERE id = ?`, f.projectID)
	return f
}

// useStubMedia puts ffmpeg tools on the Deps whose binaries are scripts: Takes of the fake models are
// not video files, so ffprobe finds 4 seconds in anything and ffmpeg writes an empty output file.
func useStubMedia(t *testing.T) func(*service.Deps) {
	t.Helper()
	return func(d *service.Deps) {
		bin := t.TempDir()
		scripts := map[string]string{
			"ffprobe": "#!/bin/sh\necho '{\"format\":{\"duration\":\"4\"},\"streams\":[{\"codec_type\":\"video\",\"width\":1280,\"height\":720,\"r_frame_rate\":\"24\"}]}'\n",
			"ffmpeg":  "#!/bin/sh\nfor last; do :; done\n: > \"$last\"\n",
		}
		for name, script := range scripts {
			require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700)) // #nosec G306 -- a test executable
		}
		t.Setenv("PATH", bin)
		tools, err := media.Look()
		require.NoError(t, err)
		d.Media = &tools
	}
}

func TestAdvanceAuto_AFailedStageIsNotRetriedOrAnnouncedAgainByUnrelatedUpdates(t *testing.T) {
	f := autoAudioFixture(t)
	planned := f.llm.calls(llm.AgentAudioDirector)

	for range 5 { // every job update of any Project wakes the chain
		f.svc.Editor.ResumeEditing()
		f.waitEditingWorkerIdle(t)
	}

	assert.Equal(t, 1, f.countNotices(t), "the same stop is announced once")
	assert.Equal(t, planned, f.llm.calls(llm.AgentAudioDirector), "the Audio Director is not paid again")
}

func TestAdvanceAuto_ARepairingProjectStartsTheRoughCutWhenTheLastTakeIsSelected(t *testing.T) {
	f := autoFixture(t)
	// An answered Escalation card leaves the Project in REPAIRING (domain.EscalationResumeState).
	f.execSQL(t, `UPDATE project SET state = 'REPAIRING' WHERE id = ?`, f.projectID)

	f.selectTakeOf(t, f.shotID)

	require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, 1, f.countNotices(c)) }, 15*time.Second, 10*time.Millisecond, "the chain ran: Rough Cut, Editor Judge, then the audio that cannot be made")
	assert.Equal(t, domain.StateAudio, f.state(t))
}

func TestAdvanceAuto_TheUsersAnswerRunsTheFailedStageAgain(t *testing.T) {
	f := autoAudioFixture(t)

	f.svc.Editor.RetryAuto(f.projectID) // what an answered Approval card does

	require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, 2, f.countNotices(c)) }, 15*time.Second, 10*time.Millisecond)
}

func TestEditorClose_CancelsARunningAutoStageInsteadOfWaitingForIt(t *testing.T) {
	f := autoFixture(t)
	entered := make(chan struct{})
	f.llm.editorHold = func(ctx context.Context) error {
		close(entered)
		<-ctx.Done() // the Editor Judge goes on until it is told to stop
		return ctx.Err()
	}
	f.selectTakeOf(t, f.shotID)
	select {
	case <-entered:
	case <-time.After(15 * time.Second):
		t.Fatal("the chain never reached the Editor Judge")
	}

	closed := make(chan struct{})
	go func() { f.svc.Close(); close(closed) }()

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waits for the AUTO stage")
	}
	assert.Zero(t, f.countNotices(t), "a stage cut short by the shutdown is not reported as a failure")
}

func TestEditorClose_AnAnswerAfterCloseStartsNothing(t *testing.T) {
	f := autoAudioFixture(t)
	f.svc.Close()

	f.svc.Editor.RetryAuto(f.projectID)

	time.Sleep(200 * time.Millisecond)
	assert.Equal(t, 1, f.countNotices(t), "the chain does not run after Close")
}

func (noKeySpeech) CheckKey() error { return audiodirector.ErrNoAPIKey }

// Regression test of Issue #1323: an AUTO Project stopped in EDITING on a Re-edit verdict.
func TestAdvanceAuto_AReEditIsAppliedAndJudgedAgain(t *testing.T) {
	f := autoFixture(t)
	answers := []string{
		`{"verdict":"re_edit","findings":[{"clip_index":1,"issue":"長い","action":"短くする"}]}`,
		`{"clips":[{"clip_index":1,"out_point":3}]}`,
		`{"verdict":"pass","findings":[]}`,
	}
	f.llm.editorHold = func(context.Context) error {
		f.llm.editor, answers = answers[0], answers[1:]
		return nil
	}

	f.selectTakeOf(t, f.shotID)

	require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, 1, f.countNotices(c)) }, 15*time.Second, 10*time.Millisecond)
	assert.Equal(t, domain.StateAudio, f.state(t), "re-edited, passed, and on to the audio")
}
