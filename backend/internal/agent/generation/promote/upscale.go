package promote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/generation/assetfile"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/enhancevideo"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg/videoenhance"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// interpolationMultiplier is how many frames the interpolation makes of one.
const interpolationMultiplier = 2

// Enhancer is the first local video enhancement workflow of the operation that can be used now, "" when there is none (not installed, the
// server not registered, the age gate, or the vendor paused).
func Enhancer(a *modeladapter.Adapter, op videoenhance.Op) domain.ModelName {
	cfg := a.Config()
	for _, key := range slices.Sorted(maps.Keys(cfg.LocalModels)) {
		endpoint, name, ok := localcfg.SplitKey(key)
		m := cfg.LocalModels[key]
		if !ok || cfg.Endpoints[endpoint].Kind != localcfg.KindComfyUI || !m.IsVideoEnhance() || m.Workflow.VideoEnhance.Op != op {
			continue
		}
		id := domain.ModelName(localcfg.ID(localcfg.KindComfyUI, endpoint, name))
		if a.Gate.Check(id) == nil && a.Unavailable(id) == "" {
			return id
		}
	}
	return ""
}

// Runner runs the upscale of a Job.
type Runner struct {
	Adapter *modeladapter.Adapter
	Files   assetfile.Store
	Gens    *repository.GenerationRepository
}

// takeParameters is take.model_parameters of an upscaled Take.
type takeParameters struct {
	domain.TakeLineage
	draft.Mark
	Resolution      string           `json:"resolution"`
	DurationSeconds float64          `json:"duration_seconds"`
	Upscaler        domain.ModelName `json:"upscale_model"`
	Interpolator    domain.ModelName `json:"interpolation_model,omitempty"`
}

// Upscale makes the draft Take's video larger (and smoother) and stores it as a new Take of the Shot, whose ID it returns. The local
// workflows have no price, so nothing is written to the ledger but a zero.
func (r Runner) Upscale(ctx context.Context, projectID, shotID string, j Job) (string, error) {
	start := time.Now()
	data, err := os.ReadFile(filepath.Join(r.Files.Root, filepath.FromSlash(j.SourcePath))) // #nosec G304 -- the stored file of a Take under the assets directory
	if err != nil {
		return "", fmt.Errorf("read the draft take's video: %w", err)
	}
	out, err := enhancevideo.Run(ctx, r.Adapter, j.Upscaler, enhancevideo.Request{Source: modeladapter.Input{Data: data, MimeType: "video/mp4"}, Scale: j.Scale})
	if err != nil {
		return "", err
	}
	asset, err := r.Files.Save(projectID, domain.AssetVideo, out.MimeType, out.File)
	if err != nil {
		return "", err
	}
	if j.Interpolator != "" {
		upscaled := asset
		asset, err = r.interpolate(ctx, projectID, upscaled, j.Interpolator)
		r.Files.Remove(upscaled)
		if err != nil {
			return "", err
		}
	}
	mark := j.Mark().Took(start)
	params, err := json.Marshal(takeParameters{
		TakeLineage: j.Lineage, Mark: mark, Resolution: j.Target.Resolution, DurationSeconds: j.Seconds, Upscaler: j.Upscaler, Interpolator: j.Interpolator,
	})
	if err == nil {
		var takeID string
		takeID, err = r.Gens.CreateTake(context.WithoutCancel(ctx), repository.NewTake{
			ProjectID: projectID, ShotID: shotID, PromptVersionID: j.PromptVersionID, Model: j.Model, Parameters: params, Asset: asset,
		})
		if err == nil {
			return takeID, nil
		}
	}
	r.Files.Remove(asset)
	return "", err
}

// interpolate adds frames to the video of the asset and saves the result as a new asset file.
func (r Runner) interpolate(ctx context.Context, projectID string, source domain.Asset, model domain.ModelName) (domain.Asset, error) {
	fps := r.Files.FrameRate(ctx, source)
	if fps <= 0 {
		return domain.Asset{}, errors.New("promote: the frame rate of the video cannot be read (ffmpeg is needed for the interpolation)")
	}
	data, err := os.ReadFile(filepath.Join(r.Files.Root, filepath.FromSlash(source.FilePath))) // #nosec G304 -- the file saved just above
	if err != nil {
		return domain.Asset{}, fmt.Errorf("read the upscaled video: %w", err)
	}
	out, err := enhancevideo.Run(ctx, r.Adapter, model, enhancevideo.Request{
		Source: modeladapter.Input{Data: data, MimeType: source.MimeType}, Multiplier: interpolationMultiplier, OutputFPS: fps * interpolationMultiplier,
	})
	if err != nil {
		return domain.Asset{}, err
	}
	return r.Files.Save(projectID, domain.AssetVideo, out.MimeType, out.File)
}
