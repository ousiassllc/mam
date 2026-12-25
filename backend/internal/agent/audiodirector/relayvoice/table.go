// Package relayvoice is the cloud voices sold by the API aggregators (fal.ai, Replicate, OpenRouter): the table of which model each
// serves, where, at what price and with what voices, and the calls (spec/architecture/model-adapters-m3.md §14.13). The model is the
// same everywhere, ElevenLabs Multilingual v2 (it speaks Japanese), and the API key is the aggregator's own, the one the video models
// use (credential.Store key Route.Vendor): nothing is registered twice.
//
// The endpoints, voices and list prices were read from the providers' public pages on 2026-12-24.
package relayvoice

import (
	"fmt"
	"slices"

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
