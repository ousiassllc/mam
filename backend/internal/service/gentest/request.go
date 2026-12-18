package gentest

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/gptimage"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg/sampling"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/exposedreq"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/gterr"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/history"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/modelcatalog"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/refs"

	"github.com/ousiassllc/mam/backend/internal/repository/gentestrepo"
)

// Where an input image comes from (RefInput.Source).
const (
	// FromStaged: an image uploaded to the screen or by an MCP upload ticket (StageReference); ID is its staged id.
	FromStaged = "upload"
	// FromProjectAsset: an image asset of a Project, or an audio asset for the role audio (ProjectID and the asset's ID).
	FromProjectAsset = "project_asset"
	// FromReferenceItem: an entry of a Project's Reference Library (ProjectID and the entry's ID).
	FromReferenceItem = "reference_item"
	// FromHistory: the file of a succeeded image result of the history (the result's ID).
	FromHistory = "history"
	// FromPoseLibrary: a pose picture of the pose library (poses.Library; ID is the picture's ID, "std_P001_front"), no ProjectID.
	FromPoseLibrary = history.OriginPoseLibrary
	// FromBatchInput: the stored input image of an earlier batch (its input ID, the input_id of the detail of a result). It is how "この設定でもう一度" and
	// the redo of a partial redraw put an uploaded image back: the file stays with the batch until the batch's last result is deleted.
	FromBatchInput = history.OriginBatchInput
)

// PromptInput is a prompt with its optional negative prompt.
type PromptInput struct {
	Prompt   string `json:"prompt"`
	Negative string `json:"negative_prompt,omitempty"`
}

// RefInput is an input image of a batch and the role it plays. Role is reference (the whole picture: a reference image of an
// image model, a free reference of a video model), face, style or edit (image models that take them, see
// modelcatalog.Info.ReferenceRoles), first_frame or last_frame (video). Strength (0..1, nil: localcfg.DefaultStrengthOf(role))
// is how strongly an image model shows the reference.
type RefInput struct {
	Source    string   `json:"source"`
	ID        string   `json:"id"`
	ProjectID string   `json:"project_id,omitempty"`
	Role      string   `json:"role,omitempty"`
	Strength  *float64 `json:"strength,omitempty"`
}

// LoRAInput is a LoRA of the engine (its file name in the loras folder; modelcatalog.Catalog lists them) and its strength
// (nil: localcfg.DefaultLoRAStrength).
type LoRAInput struct {
	Name     string   `json:"name"`
	Strength *float64 `json:"strength,omitempty"`
}

// Request is a batch: every model x every prompt x Count results.
type Request struct {
	Media  string   `json:"media"`
	Models []string `json:"models"`
	// Prompts: at least one; the same (prompt, negative prompt) twice counts once.
	Prompts []PromptInput `json:"prompts"`
	// Count is the results per model and prompt (default 1).
	Count int `json:"count,omitempty"`
	// AspectRatio is "W:H" (default 1:1 for an image, 16:9 for a video).
	AspectRatio string `json:"aspect_ratio,omitempty"`
	// Resolution and DurationSeconds are for video. Empty / 0 take 720p (or the model's first resolution) and 5 seconds, each
	// snapped to what the model makes.
	Resolution      string     `json:"resolution,omitempty"`
	DurationSeconds float64    `json:"duration_seconds,omitempty"`
	References      []RefInput `json:"references,omitempty"`
	// AvoidReferencePose adds localcfg.AvoidPoseNegative to the negative prompt of every image model that takes references,
	// so that the pose and the composition of a reference are not copied.
	AvoidReferencePose bool `json:"avoid_reference_pose,omitempty"`
	// LoRA is applied to every image model that can take one (modelcatalog.Info.SupportsLoRA), together with the references.
	LoRA *LoRAInput `json:"lora,omitempty"`
	// SpeedMode is how a model samples (modelcatalog.Info.SpeedModes: "fast", "standard", "lightning-4"); "" is each model's default.
	SpeedMode string `json:"speed_mode,omitempty"`
	// Seed fixes the seed (0..SeedMax): the n-th result of every model and prompt takes Seed+n-1, so that the results of the models can
	// be compared and any one can be made again. Nil takes a new random seed for every result. A model without a seed ignores it.
	Seed *int64 `json:"seed,omitempty"`
	// Sampling overrides the steps, cfg, sampler and scheduler of the models that take them (modelcatalog.Info.Sampling); the
	// others, and the steps and cfg of a model whose speed mode owns them, ignore it with a warning. The zero value overrides nothing.
	Sampling sampling.Settings `json:"sampling,omitzero"`
	// Quality is the screen's "品質" (fast / standard / high; "" is standard): where Sampling names no steps or cfg, a model takes the ones of its
	// quality preset (modelcatalog.Info.Sampling.Presets). Standard is the model's own values, so a request without it runs as it always did.
	Quality sampling.Quality `json:"quality,omitempty"`
	// Exposed are the values of the models' exposed inputs (modelcatalog.Info.Exposed), by key "<node>.<input>"; a model without that input ignores it with a warning.
	Exposed map[string]any `json:"exposed,omitempty"`
	// Mask is the inpaint mask (white redraws, black keeps), in the same shape as a reference. Nil: not a partial redraw.
	Mask *RefInput `json:"mask,omitempty"`
	// GPTImage are the settings only GPT Image 2.6 Flare and Sunburst take (gptimage.Options: complexity, GIF / SVG output). A markup image is a reference with
	// the role "markup" (a transparent PNG laid over the first other input image of an edit). A request that sets either needs every chosen model to take them
	// (modelcatalog.Info.GPTImage), else it is refused with the reason: they are never dropped.
	GPTImage gptimage.Options `json:"gpt_image,omitzero"`
	// Denoise is the redraw strength (above 0 through 1). Nil uses each model's template default (modelcatalog.Info.DenoiseDefault).
	Denoise *float64 `json:"denoise,omitempty"`
	// TranslateToEnglish translates the prompts and the negative prompts that are not English with the Reasoning LLM before
	// they are sent (once per run; English ones are left as they are). A failed translation stops the run. The zero value is
	// off: DefaultTranslate is what the screen and the MCP tools ask for when the caller does not say.
	TranslateToEnglish bool `json:"translate_to_english"`
}

var aspectPattern = regexp.MustCompile(`^[1-9][0-9]?:[1-9][0-9]?$`)

// defaultSeconds is the length asked of a video model that was not given one.
const defaultSeconds = 5.0

// validDuration reports whether seconds can be a video length: 0 (the default) or a finite positive number. NaN is false
// because every comparison with it is, and strconv.ParseFloat reads "nan" and "inf".
func validDuration(seconds float64) bool {
	return seconds >= 0 && !math.IsInf(seconds, 0)
}

// normalize checks the request against the media and the models of this setting and fills the defaults. It does not look at
// the inputs' files (resolveInputs does) and does not price anything.
func (s *Service) normalize(r Request) (Request, []modelcatalog.Info, error) {
	r.Media = strings.TrimSpace(r.Media)
	if r.Media != gentestrepo.MediaImage && r.Media != gentestrepo.MediaVideo {
		return r, nil, gterr.Invalid("画像か動画かを選んでください")
	}
	models, err := s.chosenModels(r)
	if err != nil {
		return r, nil, err
	}
	if r.Prompts, err = cleanPrompts(r.Prompts); err != nil {
		return r, nil, err
	}
	if r.Count == 0 {
		r.Count = 1
	}
	if r.Count < 1 || r.Count > MaxCount {
		return r, nil, gterr.Invalid("本数は 1〜%d にしてください", MaxCount)
	}
	if r.AspectRatio = strings.TrimSpace(r.AspectRatio); r.AspectRatio == "" {
		r.AspectRatio = map[string]string{gentestrepo.MediaImage: "1:1", gentestrepo.MediaVideo: "16:9"}[r.Media]
	}
	if !aspectPattern.MatchString(r.AspectRatio) {
		return r, nil, gterr.Invalid("縦横比は 16:9 のように指定してください")
	}
	if r.Media == gentestrepo.MediaImage && (r.Resolution != "" || r.DurationSeconds != 0) {
		return r, nil, gterr.Invalid("解像度と長さは動画だけで指定できます")
	}
	if !validDuration(r.DurationSeconds) {
		return r, nil, gterr.Invalid("長さは 0 より大きい秒数にしてください")
	}
	if r.Media == gentestrepo.MediaVideo && r.DurationSeconds == 0 {
		r.DurationSeconds = defaultSeconds
	}
	if err := s.checkReferences(r); err != nil {
		return r, nil, err
	}
	if r.LoRA != nil {
		l, err := refs.CheckLoRA(r.Media, r.LoRA.Name, r.LoRA.Strength)
		if err != nil {
			return r, nil, err
		}
		r.LoRA = &LoRAInput{Name: l.Name, Strength: &l.Strength} // a copy: the caller's request stays as it was
	}
	if r.SpeedMode, err = refs.CheckSpeedMode(r.SpeedMode); err != nil {
		return r, nil, err
	}
	if err := refs.CheckAvoidPose(r.Media, r.AvoidReferencePose); err != nil {
		return r, nil, err
	}
	if r, err = withSettings(r, models); err != nil {
		return r, nil, err
	}
	if err := exposedreq.Refuse(s.HiddenWith, models, r.Exposed); err != nil {
		return r, nil, err
	}
	if err := checkImageSettings(r, models); err != nil {
		return r, nil, err
	}
	if n := len(models) * len(r.Prompts) * r.Count; n > s.maxItems() {
		return r, nil, gterr.Invalid("1 回で作れるのは %d 本までです（今の組み合わせは %d 本）。モデル・プロンプト・本数を減らしてください", s.maxItems(), n)
	}
	return r, models, nil
}

func (s *Service) maxItems() int { return s.Adapter.Config().Gentest.Items() }

// chosenModels finds the requested models among the models of the media: each must exist and be available now.
func (s *Service) chosenModels(r Request) ([]modelcatalog.Info, error) {
	if len(r.Models) == 0 {
		return nil, gterr.Invalid("モデルを 1 つ以上選んでください")
	}
	have := s.catalog.Models(r.Media)
	var out []modelcatalog.Info
	for _, id := range r.Models {
		if slices.ContainsFunc(out, func(m modelcatalog.Info) bool { return m.ID == id }) {
			return nil, gterr.Invalid("モデル %s が重複しています", id)
		}
		i := slices.IndexFunc(have, func(m modelcatalog.Info) bool { return m.ID == id })
		if i < 0 {
			return nil, gterr.Invalid("モデル %q は選べません（%s のモデルの一覧にありません）", id, mediaLabel(r.Media))
		}
		if !have[i].Available {
			return nil, gterr.Invalid("モデル %s は今使えません: %s", have[i].Label, have[i].UnavailableMessage)
		}
		out = append(out, have[i])
	}
	return out, nil
}

func mediaLabel(media string) string {
	if media == gentestrepo.MediaVideo {
		return "動画"
	}
	return "画像"
}

// cleanPrompts trims the prompts, refuses an empty or a too long one and drops a repeated (prompt, negative prompt).
func cleanPrompts(in []PromptInput) ([]PromptInput, error) {
	var out []PromptInput
	for _, p := range in {
		p.Prompt, p.Negative = strings.TrimSpace(p.Prompt), strings.TrimSpace(p.Negative)
		if p.Prompt == "" && p.Negative == "" {
			continue // an empty row of the form
		}
		if p.Prompt == "" || utf8.RuneCountInString(p.Prompt) > MaxPromptRunes {
			return nil, gterr.Invalid("プロンプトは 1〜%d 文字で入力してください", MaxPromptRunes)
		}
		if utf8.RuneCountInString(p.Negative) > MaxPromptRunes {
			return nil, gterr.Invalid("ネガティブプロンプトは %d 文字以内にしてください", MaxPromptRunes)
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, gterr.Invalid("プロンプトを 1 つ以上入力してください")
	}
	return out, nil
}

// checkReferences checks the roles and strengths against the media. The files are read later; a model that cannot use a role is
// a warning of the estimate, not a refusal.
func (s *Service) checkReferences(r Request) error {
	if len(r.References) > MaxReferences {
		return gterr.Invalid("入力画像は %d 枚までです", MaxReferences)
	}
	firsts, lasts, audios := 0, 0, 0
	for i := range r.References {
		ref := &r.References[i]
		var err error
		if ref.Role, err = refs.CheckRole(r.Media, ref.Role, ref.Strength); err != nil {
			return err
		}
		firsts += btoi(ref.Role == gentestrepo.RoleFirstFrame)
		lasts += btoi(ref.Role == gentestrepo.RoleLastFrame)
		audios += btoi(ref.Role == gentestrepo.RoleAudio)
		if err := checkSource(*ref); err != nil {
			return err
		}
	}
	if firsts > 1 || lasts > 1 {
		return gterr.Invalid("最初のフレーム・最後のフレームは 1 枚ずつまでです")
	}
	if audios > 1 {
		return gterr.Invalid("音声ファイルは 1 つまでです")
	}
	return nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func checkSource(ref RefInput) error {
	if ref.ID == "" {
		return gterr.Invalid("入力画像の ID がありません")
	}
	if ref.Role == RoleAudio && ref.Source != FromStaged && ref.Source != FromBatchInput && ref.Source != FromProjectAsset {
		return gterr.Invalid("音声ファイルの取得元は upload・batch_input・project_asset です: %q", ref.Source)
	}
	switch ref.Source {
	case FromStaged, FromHistory, FromPoseLibrary, FromBatchInput:
	case FromProjectAsset, FromReferenceItem:
		if ref.ProjectID == "" {
			return gterr.Invalid("プロジェクトのファイルには project_id が要ります")
		}
	default:
		return gterr.Invalid("入力画像の取得元が正しくありません: %q（upload / project_asset / reference_item / history / pose_library / batch_input）", ref.Source)
	}
	return nil
}

// withSettings checks the sampling values, the quality and the values of the exposed inputs (against the models that are asked for).
func withSettings(r Request, models []modelcatalog.Info) (Request, error) {
	var err error
	if r.Sampling, err = checkSampling(r); err != nil {
		return r, err
	}
	for _, m := range models {
		if err := r.Sampling.ValidateFor(m.Sampling); err != nil {
			return r, gterr.Invalid("%s の詳細設定が正しくありません: %v", m.Label, err)
		}
	}
	if r.Quality, err = checkQuality(r.Quality); err != nil {
		return r, err
	}
	r.Exposed, err = exposedreq.Check(models, r.Exposed)
	return r, err
}
