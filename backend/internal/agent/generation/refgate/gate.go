// Package refgate is the quality gate of the generated References, Keyframes and start / end frames: each is compared
// with the supplied photos by the decision model of the role reference_gate; a rejected image is made again with a
// correction, at most MaxRetries times, and then the supplied photo takes its place (spec/spec.md §10.2).
package refgate

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/domain/refreview"
)

const (
	// MaxRetries bounds the images made again for one reference.
	MaxRetries = 2
	// minConfidence is the confidence under which a verdict is not acted on.
	minConfidence = 0.6
)

// Decider asks the decision models. *decision.Client implements it.
type Decider interface {
	Configured(role decision.Role) bool
	Decide(ctx context.Context, role decision.Role, req decision.Request) (decision.Result, error)
}

// Subject is what an image is reviewed against.
type Subject struct {
	Scope decision.Scope
	// Photos are the supplied photos the image has to match.
	Photos []decision.Image
	// Required means the image must show the subject (a Product Reference); else (a Keyframe, a frame) a shot
	// that does not show the product passes.
	Required bool
}

// Attempt makes one image; correction is "" the first time.
type Attempt func(ctx context.Context, correction string) (decision.Image, error)

var aspects = []struct{ id, label, english string }{
	{"shape", "形", "shape and proportions"},
	{"colour", "色", "colours"},
	{"logo", "ロゴ", "logo"},
	{"label", "ラベル文字", "label text"},
}

func question() map[string]decision.Question {
	const where = "The last image is the candidate. The images before it are the client's photos of the real product. "
	q := map[string]decision.Question{"verdict": {Type: decision.TypeChoice, Instructions: where + "Does the candidate show the same product as the photos?", Criteria: map[string]string{
		"same":      "The same product: shape, colours, logo and label agree with the photos",
		"different": "A product is shown but it differs from the photos in shape, colours, logo or label",
		"not_shown": "The candidate does not show the product at all",
	}}}
	for _, a := range aspects {
		q[a.id] = decision.Question{Type: decision.TypeNoul, Instructions: where + "If the candidate shows the product, do its " + a.english + " agree with the photos?"}
	}
	return q
}

type verdict struct {
	status refreview.Status // Passed, Unsure, Unreviewed or Fallback (= rejected)
	wrong  []int            // indexes of aspects that do not agree
	model  string
}

func review(ctx context.Context, d Decider, s Subject, img decision.Image, logger *slog.Logger) verdict {
	res, err := d.Decide(ctx, decision.RoleReferenceGate, decision.Request{
		Scope: s.Scope, Images: append(slices.Clone(s.Photos), fitted(img.MimeType, img.Data)), Questions: question(),
	})
	if err != nil {
		if !errors.Is(err, decision.ErrNotConfigured) {
			logger.Warn("reference gate could not review the image", "shot_id", s.Scope.ShotID, "err", err)
		}
		return verdict{status: refreview.Unreviewed}
	}
	a, v := res.Answers["verdict"], verdict{status: refreview.Passed, model: res.Model}
	rejected := a.Choice == "different" || (a.Choice == "not_shown" && s.Required)
	switch {
	case a.Confidence < minConfidence:
		v.status = refreview.Unsure
	case rejected:
		v.status = refreview.Fallback
		for i, asp := range aspects {
			if res.Answers[asp.id].Noul < 0.5 {
				v.wrong = append(v.wrong, i)
			}
		}
	}
	return v
}

// Run makes an image with make and reviews it, making it again after a rejection. It returns the record of the
// review and whether the supplied photo has to take the image's place. A nil record means the gate is off (no
// model, or no photos). Only a failure of the first attempt is an error: a later one ends in the fallback.
// discard removes the image of the last attempt before it is replaced.
func Run(ctx context.Context, d Decider, logger *slog.Logger, s Subject, make Attempt, discard func()) (*refreview.Review, bool, error) {
	img, err := make(ctx, "")
	if err != nil || d == nil || len(s.Photos) == 0 || !d.Configured(decision.RoleReferenceGate) {
		return nil, false, err
	}
	record := &refreview.Review{Attempts: 1}
	for {
		v := review(ctx, d, s, img, logger)
		record.Model = v.model
		if v.status != refreview.Fallback {
			record.Status = v.status
			return record, false, ctx.Err()
		}
		var wrong, english []string
		for _, i := range v.wrong {
			wrong, english = append(wrong, aspects[i].label), append(english, aspects[i].english)
		}
		if len(wrong) == 0 {
			wrong, english = []string{"商品"}, []string{"product identity"}
		}
		for _, w := range wrong {
			if !slices.Contains(record.Reasons, w) {
				record.Reasons = append(record.Reasons, w)
			}
		}
		discard()
		if record.Attempts > MaxRetries {
			break
		}
		correction := "Correction: the previous image did not match the supplied product photo (" + strings.Join(english, ", ") +
			"). Reproduce the product exactly as it is in the photo."
		if img, err = make(ctx, correction); err != nil {
			if ctx.Err() != nil {
				return nil, false, err
			}
			logger.Warn("reference gate retry failed; using the supplied photo", "shot_id", s.Scope.ShotID, "err", err)
			break
		}
		record.Attempts++
	}
	record.Status = refreview.Fallback
	return record, true, nil
}
