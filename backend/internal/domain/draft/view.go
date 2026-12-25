package draft

// EstimateSeconds is the length of the clip the Setting estimates.
const EstimateSeconds = 5

// Setting is draft generation of a Project with the estimate of one clip of each stage, as the models of its Quality Policy are now.
type Setting struct {
	ProjectID string `json:"project_id"`
	Enabled   bool   `json:"enabled" jsonschema:"true なら Take を低解像度のドラフトで作り、選んだ Take だけを仕上げる（既定は false）"`
	// Estimate is nil when generation is not configured.
	Estimate *Estimate `json:"estimate,omitempty" jsonschema:"Quality Policy の主モデルで 5 秒の 1 本を作る見積り"`
}

// Estimate is the time and cost of one clip of EstimateSeconds, as a draft and at the full resolution.
type Estimate struct {
	Model string `json:"model"`
	Draft Choice `json:"draft"`
	Full  Choice `json:"full" jsonschema:"選んだ Take を同じモデルで再生成して仕上げる場合"`
}

// Choice is one way of making a video: whether it can be used, and what it takes.
type Choice struct {
	Available  bool   `json:"available"`
	Reason     string `json:"reason,omitempty" jsonschema:"使えない理由"`
	Resolution string `json:"resolution,omitempty"`
	Cost       string `json:"cost,omitempty" jsonschema:"API 費用の見積り（不明なら「不明」）"`
	Time       string `json:"time,omitempty" jsonschema:"所要時間の見積り。同じモデル・解像度の実績の中央値（実績が無ければ「不明」）"`
}

// TakeOption is a Take of the Shot with its stage and, for a draft that can still be acted on, the ways to promote it.
type TakeOption struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Stage      string `json:"stage,omitempty" jsonschema:"draft（低解像度）/ final（仕上げ）/ 空（ドラフトの区別が無い Take）"`
	StageLabel string `json:"stage_label,omitempty"`
	Method     string `json:"method_label,omitempty" jsonschema:"仕上げた方法"`
	// PromotedFrom is the label of the draft Take a final one was made from.
	PromotedFrom   string `json:"promoted_from,omitempty"`
	PromotedFromID string `json:"promoted_from_take_id,omitempty"`
	Resolution     string `json:"resolution,omitempty"`
	ModelName      string `json:"model_name"`
	Selected       bool   `json:"selected"`
	// Recommended is the draft Take promote_take picks when no Take is named: the Selected one, else the AI Video Judge's best.
	Recommended bool    `json:"recommended"`
	Regenerate  *Choice `json:"regenerate,omitempty" jsonschema:"同じモデル・同じ Shot Spec で高解像度に作り直す"`
	Upscale     *Choice `json:"upscale,omitempty" jsonschema:"ローカルのアップスケール（SeedVR2）"`
	Interpolate *Choice `json:"interpolate,omitempty" jsonschema:"アップスケール後のフレーム補間（RIFE、2 倍）"`
}

// ShotTakes is the Takes of a Shot with their stages.
type ShotTakes struct {
	ShotID    string       `json:"shot_id"`
	ProjectID string       `json:"project_id"`
	Enabled   bool         `json:"enabled" jsonschema:"このプロジェクトでドラフト生成がオンか"`
	HasDrafts bool         `json:"has_drafts"`
	Takes     []TakeOption `json:"takes"`
}
