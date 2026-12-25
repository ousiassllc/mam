// Package takeactions answers what may be done to a Shot and its Takes now, for the pages that draw the buttons and badges.
package takeactions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/takeaction"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/textutil"
)

// Marks are the answers for one Shot.
type Marks struct {
	// Repairable holds the Takes (by ID) whose Repair is accepted now (takeaction.CheckRepair).
	Repairable map[string]bool
	// Candidates is whether the card's 生成 starts Prompt Candidate Generation (the Quality Policy calls
	// for it, generation.Orchestrator.UsesCandidates) instead of a single generation.
	Candidates bool
	// Judgeable holds the unjudged Takes (by ID) whose Judge run is accepted now (takeaction.CheckJudge).
	Judgeable map[string]bool
	// Queued is whether the generate or repair job of the GENERATING / REPAIRING Shot still waits for a worker.
	Queued bool
}

// Shot is a Shot with its Takes, and where its Marks go.
type Shot struct {
	domain.Shot
	Takes []domain.Take
	Marks *Marks
}

// Marker answers "may this Take be repaired / judged now" for the pages that draw a Repair or a
// Judge button. The decisions are takeaction.CheckRepair and takeaction.CheckJudge, the ones the server refuses
// by (POST /takes/:id/repair and /judge are 409 otherwise), so that a button is drawn exactly when the
// server accepts the request.
type Marker struct {
	Jobs     *repository.JobRepository
	Judges   *repository.JudgeRepository
	Policies *repository.PolicyRepository
	// Gen decides how the card's 生成 button generates (generation.Orchestrator.UsesCandidates); nil when
	// generation is not configured.
	Gen *generation.Orchestrator
	// JudgeOn is whether the Judge can run now (nil: not configured; ffmpeg can be set up while mam runs). Without it POST /takes/:id/judge is 503.
	JudgeOn func() bool
}

// queuedShots are the Shots whose generate or repair job waits for a worker; nil when no Shot is running.
func (r Marker) queuedShots(ctx context.Context, shots []Shot) (map[string]bool, error) {
	if !slices.ContainsFunc(shots, func(s Shot) bool { return s.State == domain.ShotGenerating || s.State == domain.ShotRepairing }) {
		return nil, nil
	}
	jobs, err := r.Jobs.ListByStatus(ctx, domain.JobQueued)
	if err != nil {
		return nil, err
	}
	queued := map[string]bool{}
	for _, j := range jobs {
		var p struct {
			ShotID string `json:"shot_id"`
		}
		if (j.Kind == domain.JobGenerate || j.Kind == domain.JobRepair) && json.Unmarshal(j.Payload, &p) == nil {
			queued[p.ShotID] = true
		}
	}
	return queued, nil
}

// Mark fills the Marks of the Shots of one Project. The Retry Policy is read once, and
// only when a Shot has Takes. Judgeable holds the Takes that were never judged (a failed run stores no
// result) and may be judged now: a judged Take is evaluated, so offering the run again would only
// crowd the row.
func (r Marker) Mark(ctx context.Context, projectID string, shots []Shot) error {
	queued, err := r.queuedShots(ctx, shots)
	if err != nil {
		return err
	}
	var policy *domain.ProjectPolicy
	for _, s := range shots {
		m := s.Marks
		*m = Marks{Queued: queued[s.ID]}
		if r.Gen != nil {
			if m.Candidates, err = r.Gen.UsesCandidates(ctx, s.Shot); err != nil {
				return err
			}
		}
		for _, t := range s.Takes {
			if policy == nil {
				p, err := r.Policies.Get(ctx, projectID)
				if err != nil {
					return err
				}
				policy = &p
			}
			var latest *domain.JudgeResult
			res, err := r.Judges.Latest(ctx, t.ID)
			switch {
			case err == nil:
				latest = &res
			case !errors.Is(err, repository.ErrNotFound):
				return err
			}
			if takeaction.CheckRepair(latest, policy.Effective(), policy.Template, s.State) == takeaction.RepairAllowed {
				if m.Repairable == nil {
					m.Repairable = map[string]bool{}
				}
				m.Repairable[t.ID] = true
			}
			if latest != nil || r.JudgeOn == nil || !r.JudgeOn() || t.Status == domain.TakeRejected { // an excluded Take is not offered a run
				continue
			}
			pending, err := r.Judges.JudgePending(ctx, t.ID)
			if err != nil {
				return err
			}
			if takeaction.CheckJudge(t, pending, s.State) == takeaction.JudgeAllowed {
				if m.Judgeable == nil {
					m.Judgeable = map[string]bool{}
				}
				m.Judgeable[t.ID] = true
			}
		}
	}
	return nil
}

// ErrNoAIPick is AdoptAIPick on a Shot with neither an AI Pick nor a Selected Take. Its text is for the user.
var ErrNoAIPick = errors.New("この Shot には AI Pick の Take がないため、自動では採用できません。Take 比較から使う Take を選んでください")

// AdoptAIPick makes the AI Pick among the Takes of a Shot the Selected Take through selectTake and returns what to tell
// the user; a Shot whose Take is already the one asked for is left as it is.
func AdoptAIPick(takes []domain.TakeInfo, selectTake func(takeID string) error) (string, error) {
	pick := slices.IndexFunc(takes, func(t domain.TakeInfo) bool { return t.Status == domain.TakeAIPick })
	used := slices.IndexFunc(takes, func(t domain.TakeInfo) bool { return t.Adopted })
	if used >= 0 && (pick < 0 || pick == used) {
		return fmt.Sprintf("この Shot は Take %s を採用済みです。", textutil.ShortID(takes[used].ID)), nil
	}
	if pick < 0 {
		return "", ErrNoAIPick
	}
	if err := selectTake(takes[pick].ID); err != nil {
		return "", err
	}
	return fmt.Sprintf("AI Pick の Take %s を採用しました。", textutil.ShortID(takes[pick].ID)), nil
}
