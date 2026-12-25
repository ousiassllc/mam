package shotgen

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/worldcommon"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/framesvc"
)

// FrameInput names the Shot and the frame.
type FrameInput struct {
	ShotID string `json:"shot_id"`
	Frame  string `json:"frame" jsonschema:"start（開始フレーム）か end（終了フレーム）"`
}

func buildFrame(r *mcpkit.Registrar, svc *service.GenerationService) mcpkit.Handler[FrameInput, ShotJobOutput] {
	return func(ctx context.Context, in FrameInput) (ShotJobOutput, error) {
		f := frames.Frame(in.Frame)
		if !f.Valid() {
			return ShotJobOutput{}, &service.ValidationError{Field: "frame", Message: "start か end を指定してください"}
		}
		var frag service.ShotFragment
		ref, err := r.Jobs.Run(ctx, KindReferencePack, in.ShotID, func(ctx context.Context) (string, error) {
			var err error
			frag, err = svc.BuildFrame(ctx, in.ShotID, f)
			return frag.JobID, err
		})
		if err != nil {
			return ShotJobOutput{}, err
		}
		return ShotJobOutput{JobRef: ref, ShotID: frag.ID, ShotState: string(frag.State)}, nil
	}
}

// SetFrameInput names the Shot, the frame and where its new image comes from.
type SetFrameInput struct {
	ShotID      string `json:"shot_id"`
	Frame       string `json:"frame" jsonschema:"start か end"`
	Source      string `json:"source" jsonschema:"library, next_shot, none のいずれか"`
	ReferenceID string `json:"reference_id,omitempty" jsonschema:"source が library のときの Reference Library の ID"`
}

// FramesOutput is the Reference Pack of a Shot, its frames included, after a change.
type FramesOutput struct {
	ShotID     string                      `json:"shot_id"`
	References []worldcommon.PackReference `json:"references"`
}

func setFrame(svc *service.ReferenceService) mcpkit.Handler[SetFrameInput, FramesOutput] {
	return func(ctx context.Context, in SetFrameInput) (FramesOutput, error) {
		v, err := svc.SetFrame(ctx, in.ShotID, framesvc.Change{Frame: frames.Frame(in.Frame), Source: framesvc.Source(in.Source), ReferenceID: in.ReferenceID})
		if err != nil {
			return FramesOutput{}, err
		}
		return FramesOutput{ShotID: in.ShotID, References: worldcommon.PackReferences(v.References)}, nil
	}
}
