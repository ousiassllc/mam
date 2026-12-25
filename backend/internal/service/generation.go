package service

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/agegate"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/modelroute"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/broker"
	"github.com/ousiassllc/mam/backend/internal/service/gencancel"
	"github.com/ousiassllc/mam/backend/internal/service/takeactions"
	"github.com/ousiassllc/mam/backend/internal/textutil"
)

// clipInstruction cuts a direction not typed into a form (the chat's, the AI's) to domain.MaxInstructionRunes.
func clipInstruction(s string) string { return textutil.TruncateRunes(s, domain.MaxInstructionRunes) }

// GenerationService starts and cancels the generation of a Shot (F-06, F-07, F-12) and its Reference Pack (F-11), and streams progress.
type GenerationService struct {
	*core
	gencancel.Canceller                          // Cancel: the generation of one Shot
	gen                 *generation.Orchestrator // nil when generation is not configured
	shots               *repository.GenerationRepository
	progress            *broker.Broker[generation.Progress]
}

// ShotFragment is a Shot with its Project, for the fragment an action answers with.
type ShotFragment struct {
	ProjectID string
	ShotView
	JobID string // the queued job row when the action queued one (the screen ignores it; the MCP tools hand it out)
}

// GenerateShot queues the generation of the Shot and returns it in the GENERATING state (202); instruction is an optional additional direction.
func (s *GenerationService) GenerateShot(ctx context.Context, shotID, instruction string) (ShotFragment, error) {
	return s.begin(ctx, shotID, instruction, s.generationRecorder(ctx, shotID), func() (domain.Job, error) { return s.gen.Start(ctx, shotID, instruction) })
}

// GenerateCandidates queues Prompt Candidate Generation for the Shot (F-08) and returns it in the GENERATING state (202). The Generation Mode follows from the
// Quality Policy of the Project. ErrUnavailable means generation or the AI Video Judge (which picks the Best Take) is not configured.
func (s *GenerationService) GenerateCandidates(ctx context.Context, shotID, instruction string) (ShotFragment, error) {
	return s.begin(ctx, shotID, instruction, s.generationRecorder(ctx, shotID), func() (domain.Job, error) { return s.gen.StartCandidates(ctx, shotID, instruction) })
}

// BuildReferencePack queues the (re)generation of the Shot's Reference Pack and returns the Shot.
func (s *GenerationService) BuildReferencePack(ctx context.Context, shotID string) (ShotFragment, error) {
	return s.begin(ctx, shotID, "", func() {}, func() (domain.Job, error) { return s.gen.StartReferencePack(ctx, shotID) })
}

// BuildFrame queues the (re)generation of the start or end frame of the Shot alone and returns the Shot.
func (s *GenerationService) BuildFrame(ctx context.Context, shotID string, f frames.Frame) (ShotFragment, error) {
	return s.begin(ctx, shotID, "", func() {}, func() (domain.Job, error) { return s.gen.StartFrame(ctx, shotID, f) })
}

// begin runs start, which queues the work, when generation is configured and instruction is short enough; record is called once it is queued (Production Analytics).
func (s *GenerationService) begin(ctx context.Context, shotID, instruction string, record func(), start func() (domain.Job, error)) (ShotFragment, error) {
	if s.gen == nil {
		return ShotFragment{}, ErrUnavailable
	}
	if utf8.RuneCountInString(instruction) > domain.MaxInstructionRunes {
		return ShotFragment{}, invalid("additional_instruction", "%d 文字以内で入力してください", domain.MaxInstructionRunes)
	}
	job, err := start()
	if err != nil {
		return ShotFragment{}, mapGenerationError(err)
	}
	record()
	return s.shotOfJob(ctx, shotID, job)
}

// shotOfJob is the Shot with the job that was queued for it.
func (s *GenerationService) shotOfJob(ctx context.Context, shotID string, job domain.Job) (ShotFragment, error) {
	frag, err := s.Shot(ctx, shotID)
	frag.JobID = job.ID
	return frag, err
}

// Shot returns the Shot with its Takes.
func (s *GenerationService) Shot(ctx context.Context, shotID string) (ShotFragment, error) {
	ref, err := s.shots.GetShot(ctx, shotID)
	if err != nil {
		return ShotFragment{}, notFound(err)
	}
	takes, err := s.plans.ListTakes(ctx, ref.Scene.ID)
	if err != nil {
		return ShotFragment{}, err
	}
	view := ShotView{Shot: ref.Shot, Takes: takes[ref.Shot.ID], Selected: true}
	if frame, ok := ref.Shot.Storyboard(); ok {
		view.Storyboard = &frame
	}
	if err := s.takeActions.Mark(ctx, ref.ProjectID, []takeactions.Shot{{Shot: view.Shot, Takes: view.Takes, Marks: &view.Marks}}); err != nil {
		return ShotFragment{}, err
	}
	return ShotFragment{ProjectID: ref.ProjectID, ShotView: view}, nil
}

// SubscribeShot streams the progress of the Shot (WebSocket /ws/shots/:id). The first message says what the Shot is doing now:
// one being generated, judged or repaired gets its stage (a client that connects mid-work missed the earlier messages), any
// other gets "idle" (a client that connects after the work ended must not wait for it).
//
// The subscription is made before the state is read, so a done / failed message published in between
// is received, not lost. A snapshot of a running Shot is queued only when no message has arrived
// since (that one is newer); "idle" goes behind them, as the last word on a Shot that is not running.
func (s *GenerationService) SubscribeShot(ctx context.Context, shotID string) (<-chan generation.Progress, func(), error) {
	return s.subscribeShot(ctx, shotID, s.shots.GetShot)
}

// subscribeShot is SubscribeShot reading the Shot through getShot (a seam for the test of the ordering).
func (s *GenerationService) subscribeShot(ctx context.Context, shotID string, getShot func(context.Context, string) (repository.ShotRef, error)) (<-chan generation.Progress, func(), error) {
	ch, cancel := s.progress.SubscribeSend(shotID)
	ref, err := getShot(ctx, shotID)
	if err != nil {
		cancel()
		return nil, nil, notFound(err)
	}
	snapshot, running := progressSnapshot(ref.Shot)
	s.progress.SendTo(ch, snapshot, running)
	return ch, cancel, nil
}

// progressSnapshot is the progress message that matches the state of a Shot, and whether work is
// running on it. It uses the states the Shot card draws a Spinner for.
func progressSnapshot(shot domain.Shot) (generation.Progress, bool) {
	p := generation.Progress{ShotID: shot.ID, Stage: generation.StageIdle}
	switch shot.State {
	case domain.ShotGenerating:
		p.Stage = generation.StageGenerating
	case domain.ShotJudging:
		p.Action, p.Stage = generation.ActionJudge, generation.StageJudging
	case domain.ShotRepairing:
		p.Action, p.Stage = generation.ActionRepair, generation.StageRepairing
	default:
		return p, false
	}
	return p, true
}

func mapGenerationError(err error) error {
	switch {
	case errors.Is(err, generation.ErrShotBusy):
		return ErrBusy
	case errors.Is(err, generation.ErrBudgetExceeded):
		return ErrBudgetExceeded
	case errors.Is(err, agegate.ErrRefused): // an adult model while the age confirmation is off: tell the user how to go on
		return conflict("%s", agegate.Reason(err))
	case errors.Is(err, modelroute.ErrNoUsableModel): // no model can be used now: the cause and the ways out, as the chat says them
		return conflict("%s", generation.FailureReason(err))
	case errors.Is(err, generation.ErrJudgeUnavailable):
		return ErrUnavailable
	case errors.Is(err, repository.ErrLocked):
		return lockedError(err)
	}
	return notFound(err)
}
