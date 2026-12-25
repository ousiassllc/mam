// Package framegen says what one start or end frame of a Shot is made from when it is (re)made on its own (Issue #1303): the image prompt, and the images of the Reference Pack
// that go to the image model with it. The Generation Orchestrator makes the image the way it makes every image of a Pack.
package framegen

import (
	"context"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refimage"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/frames"
)

// ErrNoStartFrame refuses a frame of a Shot whose Reference Pack has no Keyframe: both frames are made from it.
func ErrNoStartFrame() error {
	return apperr.New(apperr.CodeInputMissing).With("param", "first_frame").
		WithCause("開始フレーム（Keyframe）がありません。先に Reference Pack を作成してください。").WithDetail("the Shot has no Keyframe")
}

// Prepare is the plan of the frame and the model inputs it is made from. A start frame is made again from its own prompt and the Character, Product and Location References
// (the Product first when the client supplied photos, so that a model taking one image holds the package). An end frame is the start frame edited: it goes first.
func Prepare(ctx context.Context, images *refimage.Reader, shot domain.Shot, f frames.Frame, supplied bool) (artdirector.Plan, []modeladapter.Input, error) {
	refs := shot.References()
	start, ok := frames.Find(refs, frames.Start)
	if !ok {
		return artdirector.Plan{}, nil, ErrNoStartFrame()
	}
	identity := slices.DeleteFunc(slices.Clone(refs), func(r domain.Reference) bool {
		return r.Kind != domain.RefCharacter && r.Kind != domain.RefProduct && r.Kind != domain.RefLocation
	})
	if supplied {
		slices.SortStableFunc(identity, func(a, b domain.Reference) int { return productFirst(a) - productFirst(b) })
	}
	plan := artdirector.Plan{Kind: f.Kind(), Prompt: start.Prompt}
	if plan.Prompt == "" { // a start frame the user chose from the Library has no prompt
		plan.Prompt = describe("The first frame of the shot, one single picture.", shot)
	}
	var inputs []modeladapter.Input
	if f == frames.End {
		plan.Prompt = endPrompt(shot, start.Prompt)
		in, ok, err := images.Input(ctx, start)
		if err != nil {
			return plan, nil, err
		}
		if !ok {
			return plan, nil, ErrNoStartFrame()
		}
		inputs = append(inputs, in)
	}
	for _, r := range identity {
		in, ok, err := images.Input(ctx, r)
		if err != nil {
			return plan, nil, err
		}
		if ok {
			inputs = append(inputs, in)
		}
	}
	return plan, inputs, nil
}

func productFirst(r domain.Reference) int {
	if r.Kind == domain.RefProduct {
		return 0
	}
	return 1
}

// endPrompt asks for the last frame as an edit of the first one.
func endPrompt(shot domain.Shot, start string) string {
	head := "The last frame of the same shot, one single picture. Edit the first input image, which is the first frame of the shot: keep the same characters, product, setting, lighting, lens and visual style, and change only what has happened by the end of the shot."
	if _, ok := shot.CanonicalSpec(); !ok && start != "" {
		head += " The first frame shows: " + start
	}
	return describe(head, shot)
}

// describe adds what the Shot Spec says about the Shot, and the constraints of every image, to head.
func describe(head string, shot domain.Shot) string {
	parts := []string{head}
	if spec, ok := shot.CanonicalSpec(); ok {
		parts = append(parts, "Shot: "+spec.ShotObjective+".")
		if n := len(spec.Acting); n > 0 && strings.HasPrefix(head, "The last") {
			parts = append(parts, "At the end of the shot: "+spec.Acting[n-1].Action+".")
		}
		if spec.Camera.Movement != "" && strings.HasPrefix(head, "The last") {
			parts = append(parts, "The camera has finished this movement: "+spec.Camera.Movement+".")
		}
		parts = append(parts, "Framing: "+spec.Camera.Framing+".")
	}
	return strings.Join(parts, " ") + " Constraints: " + textel.NoTextDirective + "; " + textel.SafeAreaDirective + "."
}
