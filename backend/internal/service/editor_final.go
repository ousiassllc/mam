package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/agent/finalqc"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/qcinput"
)

// FinalQC runs Final QC on the latest Edit and Audio Timelines (POST /projects/:id/final-qc). The
// Project must be in AUDIO. PASS moves it to READY (through the Final checkpoint when the
// Confirmation Level asks for it); FAIL sends it back to the stage that has the problem.
// Final QC always inspects the trunk; viewBranchID only picks the Branch whose editor panel is
// answered ("" is the trunk), so that the panel the button was pressed in keeps its scope.
func (s *EditorService) FinalQC(ctx context.Context, projectID, viewBranchID string) (EditorView, error) {
	release, err := s.acquire(projectID)
	if err != nil {
		return EditorView{}, err
	}
	defer release()

	project, err := s.getProject(ctx, projectID)
	if err != nil {
		return EditorView{}, err
	}
	if project.State != domain.StateAudio && project.State != domain.StateFinalQC {
		return EditorView{}, conflict("Final QC を実行できるのは音声を作った後（AUDIO）です（現在: %s）", project.State)
	}
	in, err := s.finalQCInput(ctx, projectID)
	if err != nil {
		return EditorView{}, err
	}
	if err := s.projects.Transition(ctx, projectID, domain.StateFinalQC); err != nil {
		return EditorView{}, err
	}
	findings := finalqc.Check(in)
	verdict := domain.FinalQCPass
	if finalqc.Failed(findings) {
		verdict = domain.FinalQCFail
	}
	res, err := s.editors.SaveFinalQC(ctx, projectID, in.Audio.ID, verdict, findings)
	if err != nil {
		s.backTo(ctx, projectID, domain.StateAudio)
		return EditorView{}, err
	}
	if err := s.afterFinalQC(ctx, in, res, findings); err != nil {
		s.backTo(ctx, projectID, domain.StateAudio)
		return EditorView{}, err
	}
	return s.View(ctx, projectID, viewBranchID)
}

// finalQCInput gathers what Final QC checks: the latest Edit and Audio Timelines, whether the mix
// and the Take files are there, the required texts of the Brief with the delivery size, and the Brand constraints.
func (s *EditorService) finalQCInput(ctx context.Context, projectID string) (finalqc.Input, error) {
	edit, err := s.editors.LatestEditTimeline(ctx, projectID, "")
	if err != nil {
		return finalqc.Input{}, notFound(err)
	}
	audio, err := s.editors.LatestAudioTimeline(ctx, projectID, "")
	if errors.Is(err, repository.ErrNotFound) {
		return finalqc.Input{}, conflict("音声がまだありません。先に音声を作成してください")
	}
	if err != nil {
		return finalqc.Input{}, err
	}
	in := finalqc.Input{Edit: edit, Audio: audio, MixFileExists: s.fileExists(audio.Timeline.MixPath)}
	sources, err := s.loadSources(ctx, clipTakeIDs(edit.Timeline.Clips))
	if err != nil {
		return finalqc.Input{}, err
	}
	for i, c := range edit.Timeline.Clips {
		if _, ok := sources.take(ctx, c.TakeID); !ok {
			in.MissingClips = append(in.MissingClips, i+1)
		}
	}
	brief, opts, err := s.briefOptions(ctx, projectID)
	if err != nil {
		return finalqc.Input{}, err
	}
	in.Required = brief.RequiredTexts
	if in.Width, in.Height, err = opts.Size(); err != nil {
		return finalqc.Input{}, err
	}
	if err := s.brandInput(ctx, projectID, &in); err != nil {
		return finalqc.Input{}, err
	}
	return in, nil
}

// afterFinalQC carries out the result: FAIL sends the Project back to the stage that has the
// problem; PASS asks for the Final checkpoint or goes to READY at once.
func (s *EditorService) afterFinalQC(ctx context.Context, in finalqc.Input, res domain.FinalQCResult, findings []domain.QCFinding) error {
	projectID := in.Edit.ProjectID
	if res.Verdict == domain.FinalQCFail {
		stage := finalqc.ReturnStage(findings)
		if err := s.projects.Transition(ctx, projectID, stage); err != nil {
			return err
		}
		s.announce(ctx, projectID, assistantText(fmt.Sprintf("Final QC: FAIL。%s に戻します。\n%s", qcinput.StageLabel(stage), qcinput.Describe(findings))))
		return nil
	}
	summary := fmt.Sprintf("Final QC に合格しました（%.1f 秒 / %.1f LUFS）。書き出してよいですか？", in.Edit.Timeline.Duration(), in.Audio.Timeline.MeasuredLUFS)
	if len(findings) > 0 {
		summary += "\n" + qcinput.Describe(findings)
	}
	posted, err := s.chatSvc.RequestApproval(ctx, projectID, domain.CheckpointFinal, summary, res.ID)
	if err != nil || posted {
		return err
	}
	if err := s.projects.Transition(ctx, projectID, domain.StateReady); err != nil {
		return err
	}
	text := "Final QC: PASS。書き出しの準備ができました。"
	if len(findings) > 0 {
		text += "\n" + qcinput.Describe(findings)
	}
	s.announce(ctx, projectID, assistantText(text))
	return nil
}

// brandInput gives Final QC what the Brand / Safety Constraints are checked against (qcinput.Brand).
func (s *EditorService) brandInput(ctx context.Context, projectID string, in *finalqc.Input) error {
	brand, err := s.brands.List(ctx, projectID)
	if err != nil || len(brand) == 0 {
		return err
	}
	idx, err := s.shotIndex(ctx, projectID, "")
	if err != nil {
		return err
	}
	scenes, err := s.audioScenes(ctx, projectID, "", in.Edit.Timeline)
	if err != nil {
		return err
	}
	specOf := func(shotID string) (domain.ShotSpec, bool) {
		r, ok := idx.byID[shotID]
		if !ok {
			return domain.ShotSpec{}, false
		}
		return r.Shot.CanonicalSpec()
	}
	return qcinput.Brand(ctx, in, brand, scenes, specOf, s.judges)
}
