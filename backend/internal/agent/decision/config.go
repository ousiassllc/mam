// Package decision is the Decision Model Adapter: the models that answer typed questions (yes/no, choice)
// about images and structured data, chosen per role like every other model (spec/architecture/model-adapters.md §4.6).
//
// A role with no assignment is off: nothing is called and the caller behaves as it did without the role.
package decision

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
)

// Role is a job a decision model does.
type Role string

// Roles.
const (
	RoleReferenceGate   Role = "reference_gate"   // the quality gate of References, Keyframes and start / end frames
	RoleAssetClassifier Role = "asset_classifier" // front / lifestyle / logo of the supplied images
	RoleRepairRouter    Role = "repair_router"    // the front-stage choice of the repair strategy
)

// Roles lists the roles in display order.
func Roles() []Role { return []Role{RoleReferenceGate, RoleAssetClassifier, RoleRepairRouter} }

// Label is the display name of the role.
func (r Role) Label() string {
	switch r {
	case RoleReferenceGate:
		return "参照の品質ゲート"
	case RoleAssetClassifier:
		return "支給画像の仕分け"
	case RoleRepairRouter:
		return "Repair の前段選別"
	}
	return string(r)
}

// Providers that speak the System One API. Every provider of the LLM assignment (llm.Providers) is a
// provider too: an existing VLM answers the questions, "local" being a local VLM.
const (
	ProviderTypeSafe   = "typesafe"        // TypeSafe AI (Jev)
	ProviderCloudflare = "cloudflare"      // Cloudflare Workers AI (Clef, and Jev through AI Gateway)
	ProviderOpenRouter = "openrouter"      // the relay: OpenRouter's System One endpoint
	ProviderLocalOne   = "local-systemone" // a System One compatible server on this PC or the LAN (an open-weight Clef)
)

// Providers lists the providers in display order.
func Providers() []string {
	out := []string{ProviderTypeSafe, ProviderCloudflare, ProviderOpenRouter, ProviderLocalOne}
	for _, p := range llm.Providers() {
		out = append(out, string(p))
	}
	return out
}

// Target is one provider and one model of it. The zero Target is "none".
type Target struct {
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

// Set reports whether the target names anything.
func (t Target) Set() bool { return t.Provider != "" || t.Model != "" }

// Route is the assignment of one role; Fallback is optional.
type Route struct {
	Primary  Target `json:"primary"`
	Fallback Target `json:"fallback,omitzero"`
}

// Config is the decision model setting (decision.json of the data directory).
type Config struct {
	Roles map[Role]Route `json:"roles,omitempty"`
	// CloudflareAccountID is the account the Workers AI calls go to (not a secret; the API token is a credential).
	CloudflareAccountID string `json:"cloudflare_account_id,omitempty"`
	// LocalBaseURL is the origin of the local System One server, without "/v1".
	LocalBaseURL string `json:"local_base_url,omitempty"`
}

// MaxModelBytes bounds a model name.
const MaxModelBytes = 128

var (
	jevVersion = regexp.MustCompile(`^jev-\d+\.\d+\.\d+$`)
	accountID  = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// Validate rejects an assignment that could not be called.
func (c Config) Validate() error {
	var errs []error
	for role, route := range c.Roles {
		if !slices.Contains(Roles(), role) {
			errs = append(errs, fmt.Errorf("%q は判断モデルのロールではありません", role))
			continue
		}
		if !route.Primary.Set() {
			errs = append(errs, fmt.Errorf("%s: プライマリを指定してください", role.Label()))
			continue
		}
		targets := []Target{route.Primary}
		if route.Fallback.Set() {
			targets = append(targets, route.Fallback)
		}
		for _, t := range targets {
			if err := c.checkTarget(t); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", role.Label(), err))
			}
		}
	}
	if c.CloudflareAccountID != "" && !accountID.MatchString(c.CloudflareAccountID) {
		errs = append(errs, errors.New("アカウント ID（Cloudflare）は 32 桁の 16 進数です"))
	}
	if c.LocalBaseURL != "" {
		if err := localcfg.CheckBaseURL(c.LocalBaseURL); err != nil {
			errs = append(errs, fmt.Errorf("ローカル判断サーバーのアドレス: %w", err))
		}
	}
	return errors.Join(errs...)
}

func (c Config) checkTarget(t Target) error {
	switch {
	case !slices.Contains(Providers(), t.Provider):
		return fmt.Errorf("%q は未対応のプロバイダーです", t.Provider)
	case t.Model == "" || len(t.Model) > MaxModelBytes || strings.ContainsAny(t.Model, " \t\r\n?#"):
		return errors.New("モデル名を空白なしで入力してください")
	case t.Provider == ProviderTypeSafe && !jevVersion.MatchString(t.Model):
		return errors.New("TypeSafe のモデルは固定版（jev-1.14.0 の形）を指定してください。jev-latest などの別名は使えません")
	case t.Provider == ProviderCloudflare && !strings.HasPrefix(t.Model, "@cf/cloudflare/clef") && !strings.HasPrefix(t.Model, "typesafe/"):
		return errors.New("プロバイダー Cloudflare のモデルは @cf/cloudflare/clef… か typesafe/jev… を指定してください")
	case t.Provider == ProviderCloudflare && c.CloudflareAccountID == "":
		return errors.New("プロバイダー Cloudflare を使うにはアカウント ID が必要です")
	case t.Provider == ProviderLocalOne && c.LocalBaseURL == "":
		return errors.New("ローカル判断サーバーを使うにはアドレスが必要です")
	}
	return nil
}
