package credentials

import view "github.com/ousiassllc/mam/backend/internal/web/organisms/settings/credentials"

// info is what a provider's card says besides its name: what the key is for and where to get one.
type info struct {
	purpose string
	// keyURL is a page of the provider's own documentation or console where a key is created. Only the ones found in the
	// provider's official documentation (2026-10-25) are here; a provider without one has no link.
	keyURL string
}

// providerInfo is the purpose of each key (spec/architecture/model-adapters.md) by provider ID.
var providerInfo = map[string]info{
	"anthropic":  {"テキスト生成（Claude。Agent の LLM）", "https://platform.claude.com/settings/keys"},
	"openai":     {"テキスト生成（GPT-5 系）と画像生成（GPT Image 2.6 Flare・Sunburst、GPT Image 2）", ""},
	"google":     {"テキスト生成（Gemini）・画像生成（Nano Banana）・動画生成（Gemini Omni Flash）", "https://aistudio.google.com/apikey"},
	"flux":       {"画像生成（FLUX.2）", "https://dashboard.bfl.ai"},
	"kling":      {"動画生成（Kling 3.0。公式 API の直結。キーは ACCESS_KEY:SECRET_KEY の形。Kling 4.0 は次の「Kling 4.0」に API キーを入れる。「API プロバイダー」で OpenRouter・fal.ai・Replicate を選ぶとこのキーは使われない）", ""},
	"kling4":     {"動画生成（Kling 4.0。キーは Kling の API キー 1 つ。Kling 3.0 の ACCESS_KEY:SECRET_KEY とは別）", ""},
	"seedance":   {"動画生成（Seedance 2.0・2.5）", ""},
	"runway":     {"動画生成（Runway Gen-4.5）", "https://dev.runway.com"},
	"minimax":    {"動画生成（MiniMax H3・H3 Max。キーは MiniMax の API キー 1 つ。従量課金（Pay-as-you-go）の API が要る）", "https://platform.minimax.io/user-center/basic-information/interface-key"},
	"alibaba":    {"動画生成（Wan 3.0。キーは「ワークスペース ID:API キー」の形（Singapore リージョン）。ワークスペース ID は Model Studio の Workspace Management の API Host の先頭（例: llm-xxx）、API キーは同じリージョンのもの）", "https://www.alibabacloud.com/help/en/model-studio/get-api-key"},
	"luma":       {"動画生成（Luma Ray 3.2。キーは Luma Agents API の API キー 1 つ。画像・動画の API キーで、Luma アプリのものとは別）", "https://platform.lumalabs.ai"},
	"openrouter": {"動画生成（Kling 3.0）と音声合成（ElevenLabs）。「API プロバイダー」「音声・口パク」で OpenRouter を選んだ方に使う。キーは OpenRouter の API キー 1 つ。従量のクレジット課金", "https://openrouter.ai/settings/keys"},
	"fal":        {"動画生成（Kling 3.0・4.0）と音声合成（ElevenLabs）。「API プロバイダー」「音声・口パク」で fal.ai を選んだ方に使う。キーは fal の API キー 1 つ。従量課金", "https://fal.ai/dashboard/keys"},
	"replicate":  {"動画生成（Kling 3.0・4.0）と音声合成（ElevenLabs）。「API プロバイダー」「音声・口パク」で Replicate を選んだ方に使う。キーは Replicate の API トークン 1 つ。従量課金", "https://replicate.com/account/api-tokens"},
	"topaz":      {"動画のアップスケール・コマ補間（Topaz Video API。有料クラウド。単発生成の「動画を大きくする・滑らかにする」で使う）", "https://account.topazlabs.com/manage-api"},
	"elevenlabs": {"音声（TTS・Music・SFX）", "https://elevenlabs.io/app/api/api-keys"},
	"synclabs":   {"Lip Sync", ""},
	"typesafe":   {"判断モデル（Jev）と Repair の Jev 計測。「テキスト生成（LLM）」の判断モデルで TypeSafe を選んだときに使う", ""},
	"cloudflare": {"判断モデル（Cloudflare Workers AI の Clef・Jev）。API トークン（Workers AI の Read と Edit）。アカウント ID は判断モデルの設定に入れる", "https://dash.cloudflare.com/?to=/:account/ai/workers-ai"},
}

func (i info) apply(v *view.ProviderView) {
	v.Purpose, v.KeyURL = i.purpose, i.keyURL
}
