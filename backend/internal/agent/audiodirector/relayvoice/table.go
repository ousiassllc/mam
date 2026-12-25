// Package relayvoice is the cloud voices sold by the API aggregators (fal.ai, Replicate, OpenRouter): the table of which model each
// serves, where, at what price and with what voices, and the calls (spec/architecture/model-adapters-m3.md §14.13). The model is
// ElevenLabs Multilingual v2 everywhere (it speaks Japanese), except for Japanese lines on fal.ai, which go to Turbo v2.5; the API key
// is the aggregator's own, the one the video models use (credential.Store key Route.Vendor): nothing is registered twice.
//
// The endpoints, voices and list prices were read from the providers' public pages on 2026-12-24 (fal.ai's Turbo v2.5 on 2026-12-25).
package relayvoice

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/localvoice"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
)

// Route is how one aggregator serves the voice.
type Route struct {
	Provider localvoice.Provider `json:"provider" jsonschema:"voice_provider の値で、API キーの provider 名: fal・replicate・openrouter"`
	// Name is the aggregator ("fal.ai").
	Name string `json:"name"`
	// Vendor names the aggregator's API key and base URL.
	Vendor modeladapter.Vendor `json:"-"`
	// Model is fal.ai's endpoint path, Replicate's "owner/name" or OpenRouter's model slug.
	Model string `json:"model" jsonschema:"そのプロバイダーで呼ぶ ElevenLabs のモデル"`
	// USDPer1000Chars is the aggregator's list price of speaking 1000 characters.
	USDPer1000Chars float64 `json:"usd_per_1000_chars" jsonschema:"見積りとコスト計上に使う 1000 文字あたりの単価（USD）"`
	// JapaneseModel, when set, speaks the lines with kana instead of Model, told language_code "ja", at JapaneseUSDPer1000Chars.
	// fal.ai needs it: Multilingual v2 takes no language there and reads Japanese as Chinese.
	JapaneseModel           string  `json:"japanese_model,omitempty" jsonschema:"かなを含む行で代わりに呼ぶモデル（日本語を指定する）。無い経由先は model のまま"`
	JapaneseUSDPer1000Chars float64 `json:"japanese_usd_per_1000_chars,omitempty" jsonschema:"japanese_model の 1000 文字あたりの単価（USD）"`
	// DialogueVoice and NarrationVoice are premade voices of the aggregator's list: they differ, as not all of them sell the
	// voices of the official defaults.
	DialogueVoice  string `json:"-"`
	NarrationVoice string `json:"-"`
	// Unsupported is what the official ElevenLabs API does and the aggregator does not.
	Unsupported string `json:"unsupported" jsonschema:"公式の ElevenLabs にあって、この経由では使えないもの"`
}

// Label is the name of the choice on the screen.
func (r Route) Label() string { return r.Name + " 経由の ElevenLabs" }

// MissingKey is the sentence of a run, the screen and the MCP tools when the aggregator's API key is not stored.
func (r Route) MissingKey() string {
	return fmt.Sprintf("声のプロバイダーに %s を選んでいますが、%s の API キーが設定されていません。設定の「API キーとログイン」で %s のキー（provider: %s）を登録してください",
		r.Label(), r.Name, r.Name, r.Vendor)
}

var routes = []Route{
	{
		Provider: localvoice.Fal, Name: "fal.ai", Vendor: modeladapter.VendorFal, Model: "fal-ai/elevenlabs/tts/multilingual-v2",
		USDPer1000Chars: 0.10, DialogueVoice: "Adam", NarrationVoice: "Rachel", Unsupported: localvoice.NoRelayClone,
		JapaneseModel: "fal-ai/elevenlabs/tts/turbo-v2.5", JapaneseUSDPer1000Chars: 0.05,
	},
	{
		Provider: localvoice.Replicate, Name: "Replicate", Vendor: modeladapter.VendorReplicate, Model: "elevenlabs/v2-multilingual",
		USDPer1000Chars: 0.10, DialogueVoice: "Roger", NarrationVoice: "Rachel", Unsupported: localvoice.NoRelayClone,
	},
	{
		Provider: localvoice.OpenRouter, Name: "OpenRouter", Vendor: modeladapter.VendorOpenRouter, Model: "elevenlabs/eleven-multilingual-v2",
		USDPer1000Chars: 0.08, DialogueVoice: "adam", NarrationVoice: "sarah", Unsupported: localvoice.NoRelayClone,
	},
}

// japanese reports whether a line is Japanese: it has kana (a line of kanji alone cannot be told from Chinese).
func japanese(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) })
}

// speaking is the model that speaks text and what 1000 characters of it cost.
func (r Route) speaking(text string) (model string, usdPer1000Chars float64) {
	if r.JapaneseModel != "" && japanese(text) {
		return r.JapaneseModel, r.JapaneseUSDPer1000Chars
	}
	return r.Model, r.USDPer1000Chars
}

// Routes lists the aggregators in the order the screen shows them. Read it, do not modify it.
func Routes() []Route { return routes }

// RouteOf is the route of p; false when p is not sold by an aggregator.
func RouteOf(p localvoice.Provider) (Route, bool) {
	i := slices.IndexFunc(routes, func(r Route) bool { return r.Provider == p })
	if i < 0 {
		return Route{}, false
	}
	return routes[i], true
}
