package refslot

import (
	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// looseStrength is the strength of a reference of an img2img model when the picture has to move away from it (a new composition):
// the default would keep the composition of the reference.
const looseStrength = 0.5

// Purpose picks the image model row of model-adapters.md §3: material the user provided and Style / Lighting / Keyframe images
// are edits and variations (Nano Banana); new Character / Product / Location references need accurate rendering (Imagen 4, or
// GPT Image 2).
func Purpose(kind domain.ReferenceKind, hasInputs bool) modeladapter.ImagePurpose {
	if composed(kind) || hasInputs {
		return modeladapter.PurposeEditReference
	}
	return modeladapter.PurposeNewReference
}

func composed(kind domain.ReferenceKind) bool {
	return kind == domain.RefStyle || kind == domain.RefLighting || kind == domain.RefKeyframe || kind == domain.RefEndFrame
}

// Request is the request of one image. Refs describe the Inputs one to one: a local workflow with a reference mode uses only
// described images. Every image is a whole-picture reference, the role every mode takes; an img2img model holds it more loosely
// for the images with a composition of their own (a detail sheet is made from the shape sheet). wf is the workflow of the model when it is a local ComfyUI one, else nil. A
// ControlNet that takes its control image as given (a pose or depth map) is not handed a photo: the images stay undescribed.
func Request(p artdirector.Plan, wf *localcfg.Workflow, ratio string, inputs []modeladapter.Input) modeladapter.ImageRequest {
	req := modeladapter.ImageRequest{Prompt: p.Prompt, AspectRatio: ratio, Inputs: inputs}
	opt := localcfg.RefOption{Role: localcfg.RoleWhole}
	if wf != nil {
		if wf.ReferenceMode == localcfg.ModeControlNet && wf.ReferencePreprocess == "" {
			return req
		}
		if wf.ReferenceMode == localcfg.ModeImg2Img && (composed(p.Kind) || p.Sheet == domain.SheetDetail) {
			opt.Strength = looseStrength
		}
	}
	for range inputs {
		req.Options.Refs = append(req.Options.Refs, opt)
	}
	return req
}
