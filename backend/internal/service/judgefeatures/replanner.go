package judgefeatures

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/judge"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	replanagent "github.com/ousiassllc/mam/backend/internal/agent/replan"
	"github.com/ousiassllc/mam/backend/internal/agent/replan/rules"
	"github.com/ousiassllc/mam/backend/internal/bgwork"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/replan"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/replanrepo"
)

// errFollowingBusy means a following Shot is being generated or repaired: the Take is looked at once it is done,
// since a proposal made now would leave that Shot out for good.
var errFollowingBusy = errors.New("judgefeatures: a following shot is busy")

// frames of the adopted Take the Replan Agent looks at.
var frameSpec = judge.SampleSpec{FPS: 2, MaxFrames: 8, MaxWidth: 768}

// ReplanDeps are the collaborators of a Replanner.
type ReplanDeps struct {
	DB  *repository.DB
	LLM llm.Completer
	// Frames samples the adopted Take; nil: the Agent works from the Judge issues alone.
	Frames    judge.FrameSource
	AssetsDir string
	// Announce posts a notice; Posted and Updated tell the clients about a card that was stored.
	Announce notice
	Posted   func(projectID string, card domain.ChatMessage)
	Updated  func(projectID, messageID string)
}

// Replanner proposes changes to the following Shots when a Shot got an adopted Take, and carries out
// the user's answer. Wake looks on one worker of its own; Scan is not safe for concurrent use.
type Replanner struct {
	ReplanDeps
	worker    *bgwork.Worker
	service   *Service
	proposals *replanrepo.Repository
}

// Replanner returns a Replanner of the Projects that have replanning on.
func (s *Service) Replanner(d ReplanDeps) *Replanner {
	r := &Replanner{ReplanDeps: d, service: s, proposals: replanrepo.New(d.DB)}
	r.worker = bgwork.NewWorker(s.logger, "replan", r.Scan)
	return r
}

// Wake asks the worker to look for newly adopted Takes; it never blocks and does nothing on nil.
func (r *Replanner) Wake() {
	if r != nil {
		r.worker.Wake()
	}
}

// Close stops the worker (nil: nothing to stop).
func (r *Replanner) Close() {
	if r != nil {
		r.worker.Close()
	}
}

// Scan looks at every adopted Take that has not been looked at yet. A Take that cannot be looked at is
// recorded as failed (it is not tried again, so that it cannot be paid for over and over).
func (r *Replanner) Scan(ctx context.Context) {
	unseen, err := r.proposals.Unseen(ctx)
	if err != nil {
		r.service.logger.Error("replan: list adopted takes failed", "err", err)
		return
	}
	for _, a := range unseen {
		if ctx.Err() != nil {
			return
		}
		if err := r.look(ctx, a); err != nil && ctx.Err() == nil {
			r.fail(ctx, a, err)
		}
	}
}

func (r *Replanner) fail(ctx context.Context, a replanrepo.Adopted, cause error) {
	r.service.logger.Error("replan failed", "shot_id", a.ShotID, "take_id", a.TakeID, "err", cause)
	p := replan.Proposal{ProjectID: a.ProjectID, ShotID: a.ShotID, TakeID: a.TakeID, Status: replan.StatusFailed}
	if _, _, err := r.proposals.Save(ctx, p, domain.ChatMessage{}); err != nil {
		r.service.logger.Error("replan: record failure failed", "shot_id", a.ShotID, "err", err)
		return
	}
	text := "後続カットの修正案を作れませんでした。モデルの設定と API キーを確認してください。採用し直すと、もう一度確認します。"
	if err := r.Announce(ctx, a.ProjectID, domain.ChatMessage{Role: domain.RoleAssistant, Kind: domain.KindText, Content: text}); err != nil {
		r.service.logger.Error("replan: post failure notice failed", "project_id", a.ProjectID, "err", err)
	}
}

// look proposes the edits for one adopted Take and stores the outcome.
func (r *Replanner) look(ctx context.Context, a replanrepo.Adopted) error {
	in, shot, err := r.input(ctx, a)
	if errors.Is(err, errFollowingBusy) {
		return nil // the end of its job wakes the worker again
	}
	if err != nil {
		return err
	}
	p := replan.Proposal{ProjectID: a.ProjectID, ShotID: a.ShotID, TakeID: a.TakeID, Status: replan.StatusNone}
	if len(in.Following) > 0 {
		if p.Summary, p.Edits, err = replanagent.Propose(ctx, r.LLM, in); err != nil {
			return err
		}
	}
	var card domain.ChatMessage
	if len(p.Edits) > 0 {
		p.Status = replan.StatusPending
		card.Content = cardText(shot, p)
	}
	card, closed, err := r.proposals.Save(ctx, p, card)
	if err != nil {
		return err
	}
	for _, id := range closed {
		r.Updated(a.ProjectID, id)
	}
	if p.Status == replan.StatusPending {
		r.Posted(a.ProjectID, card)
	}
	return nil
}

// input gathers what the Agent needs about the adopted Take and the Shots after it.
func (r *Replanner) input(ctx context.Context, a replanrepo.Adopted) (replanagent.Input, string, error) {
	var in replanagent.Input
	gens, judges := repository.NewGenerationRepository(r.DB), repository.NewJudgeRepository(r.DB)
	shot, err := gens.GetShot(ctx, a.ShotID)
	if err != nil {
		return in, "", err
	}
	take, err := judges.GetTake(ctx, a.TakeID)
	if err != nil {
		return in, "", err
	}
	in.Label, in.Spec = shot.Label(), take.SpecSnapshot
	story, err := gens.StoryShots(ctx, a.ProjectID, shot.Scene.BranchID)
	if err != nil {
		return in, "", err
	}
	projectLocks, err := repository.NewLockRepository(r.DB).ProjectLocks(ctx, a.ProjectID)
	if err != nil {
		return in, "", err
	}
	after := false
	for _, ref := range story {
		if after && ref.Shot.State.Busy() {
			return in, "", errFollowingBusy
		}
		if after {
			locks, err := gens.ShotLocks(ctx, ref.Shot.ID)
			if err != nil {
				return in, "", err
			}
			in.Following = append(in.Following, replanagent.Following{
				Target: rules.Target{Shot: ref.Shot, SceneObjective: ref.Scene.Objective, Locks: locks, ProjectLocks: projectLocks},
				Label:  ref.Label(),
			})
		}
		after = after || ref.Shot.ID == a.ShotID
	}
	if len(in.Following) == 0 {
		return in, in.Label, nil
	}
	latest, err := judges.Latest(ctx, a.TakeID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return in, "", err
	}
	in.Issues = latest.Issues
	if in.World, err = gens.WorldContext(ctx, a.ProjectID, shot.Scene.BranchID); err != nil {
		return in, "", err
	}
	if in.WorldLocks, err = repository.NewWorldRepository(r.DB).AgentLocks(ctx, a.ProjectID); err != nil {
		return in, "", err
	}
	if in.Brand, err = repository.NewBrandRepository(r.DB).List(ctx, a.ProjectID); err != nil {
		return in, "", err
	}
	in.Frames = r.frames(ctx, take.Take.FilePath)
	return in, in.Label, nil
}

// frames samples the adopted Take; none when it cannot be read (the Agent is told so).
func (r *Replanner) frames(ctx context.Context, rel string) []llm.Image {
	path := filepath.FromSlash(rel)
	if r.Frames == nil || !filepath.IsLocal(path) {
		return nil
	}
	clip, err := r.Frames.Sample(ctx, filepath.Join(r.AssetsDir, path), frameSpec)
	if err != nil {
		r.service.logger.Warn("replan: frames of the take could not be read", "err", err)
		return nil
	}
	out := make([]llm.Image, len(clip.Frames))
	for i, f := range clip.Frames {
		out[i] = llm.Image{MimeType: "image/jpeg", Data: f.JPEG, Caption: fmt.Sprintf("Frame of the adopted take at t=%.2fs", f.Time)}
	}
	return out
}

func cardText(shot string, p replan.Proposal) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s の採用 Take に合わせた、後続カットの修正案です。\n", shot)
	if p.Summary != "" {
		b.WriteString(p.Summary + "\n")
	}
	for _, e := range p.Edits {
		b.WriteString("\n" + editLine(e))
		if e.Reason != "" {
			b.WriteString("（" + e.Reason + "）")
		}
	}
	b.WriteString("\n\n「承認」で反映します（LOCK した項目は変わりません）。「修正を依頼」を押すと反映しません。")
	return b.String()
}

var fieldNames = map[replan.Field]string{
	replan.FieldSceneObjective: "Scene の目的", replan.FieldObjective: "目的", replan.FieldDuration: "尺（秒）",
	"storyboard.description": "絵コンテの説明", "storyboard.action": "アクション", "storyboard.dialogue": "台詞",
	"storyboard.framing": "構図の大きさ", "storyboard.camera": "カメラ", "storyboard.composition": "構図",
}

func editLine(e replan.Edit) string {
	name, ok := fieldNames[e.Field]
	if !ok {
		name = "Shot Spec " + strings.TrimPrefix(string(e.Field), "spec.")
	}
	return fmt.Sprintf("・%s %s: %s → %s", e.Label, name, plain(e.From), plain(e.To))
}

// plain shows a JSON value the way the user reads it.
func plain(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return "「" + s + "」"
	}
	return string(raw)
}

// Settle carries out the answer of the Approval card of a proposal and returns what the AI says about
// it. repository.ErrConflict means the proposal was answered or replaced already.
func (r *Replanner) Settle(ctx context.Context, proposalID string, approve bool) (string, error) {
	p, err := r.proposals.Get(ctx, proposalID)
	if err != nil {
		return "", err
	}
	brand, err := repository.NewBrandRepository(r.DB).List(ctx, p.ProjectID)
	if err != nil {
		return "", err
	}
	gens := repository.NewGenerationRepository(r.DB)
	source, err := gens.GetShot(ctx, p.ShotID)
	if err != nil {
		return "", err
	}
	world, err := gens.WorldContext(ctx, p.ProjectID, source.Scene.BranchID)
	if err != nil {
		return "", err
	}
	res, err := r.proposals.Resolve(ctx, proposalID, approve, func(shot domain.Shot, sceneObjective string, locks, projectLocks domain.ParameterLocks, worldLocks domain.LockSet, edits []replan.Edit) replan.Result {
		return rules.Target{Shot: shot, SceneObjective: sceneObjective, Locks: locks, ProjectLocks: projectLocks, World: world, WorldLocks: worldLocks}.Apply(edits, brand)
	})
	if err != nil {
		return "", err
	}
	if !approve {
		return "修正案は反映しませんでした。後続の Shot はそのままです。", nil
	}
	var b strings.Builder
	if len(res.Applied) == 0 {
		b.WriteString("反映できる項目はありませんでした。")
	} else {
		b.WriteString("後続の Shot に反映しました。作成済みの Take がある Shot は、必要に応じて作り直してください。")
		for _, e := range res.Applied {
			b.WriteString("\n" + editLine(e))
		}
	}
	if len(res.Skipped) > 0 {
		b.WriteString("\nLOCK・提案後の変更・生成中のため未反映:")
		for _, e := range res.Skipped {
			b.WriteString("\n" + editLine(e))
		}
	}
	return b.String(), nil
}
