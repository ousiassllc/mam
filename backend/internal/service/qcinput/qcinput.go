// Package qcinput gathers what Final QC (agent/finalqc) checks beyond the timelines themselves, and words its findings.
package qcinput

import (
	"context"
	"errors"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/finalqc"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Judges gives the latest AI Video Judge result of a Take.
type Judges interface {
	Latest(ctx context.Context, takeID string) (domain.JudgeResult, error)
}

// Brand gives in the Brand / Safety Constraints, the lines the deliverable speaks, the texts of the Shot Specs of its
// clips and the Brand Issues the AI Video Judge found in their Takes. Issues of a constraint that was deleted since are
// not counted.
func Brand(ctx context.Context, in *finalqc.Input, brand domain.BrandConstraints, scenes []audiodirector.Scene, shots map[string]repository.ShotRef, judges Judges) error {
	in.Brand = brand
	for _, sc := range scenes {
		for _, line := range sc.Lines {
			if vl, ok := domain.ParseVoiceLine(line); ok {
				in.Spoken = append(in.Spoken, vl.Text)
			}
		}
	}
	for i, c := range in.Edit.Timeline.Clips {
		if spec, ok := shots[c.ShotID].Shot.CanonicalSpec(); ok {
			in.ShotTexts = append(in.ShotTexts, spec.BrandText())
		}
		res, err := judges.Latest(ctx, c.TakeID)
		if errors.Is(err, repository.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		for _, is := range res.Issues {
			if _, ok := brand.ByID(is.BrandConstraintID); ok {
				in.ClipBrandIssues = append(in.ClipBrandIssues, finalqc.ClipBrandIssue{Clip: i + 1, Issue: is})
			}
		}
	}
	return nil
}

// StageLabel names the stage a FAIL goes back to.
func StageLabel(state domain.ProjectState) string {
	if state == domain.StateEditing {
		return "編集（EDITING）"
	}
	return "音声（AUDIO）"
}

// Describe lists the findings, one per line.
func Describe(findings []domain.QCFinding) string {
	lines := make([]string, len(findings))
	for i, f := range findings {
		lines[i] = "・" + f.Message
	}
	return strings.Join(lines, "\n")
}
