package decision

import "strings"

// inputPrice is the published price of one million input tokens (USD; output is free), 0 when it has not been
// checked. TypeSafe: docs.typesafe.ai/models (standard rate). Cloudflare: developers.cloudflare.com/workers-ai/models/clef-2.
func inputPrice(t Target) float64 {
	switch {
	case t.Provider == ProviderTypeSafe, t.Provider == ProviderCloudflare && strings.HasPrefix(t.Model, "typesafe/jev"):
		return 0.042
	case t.Provider == ProviderCloudflare && t.Model == "@cf/cloudflare/clef-2":
		return 0.24
	}
	return 0
}
