// Package civitaitools holds the MCP tools of the Civitai token of the model manager (Issue #1282): whether one is stored, storing
// or replacing it and removing it (spec/api/mcp-tools-model-manager.md). It is a package of its own because the modelmgr package is
// at its size limit. The tools call the same modelmanager.Service as the screen.
package civitaitools

import (
	"context"
	"net/http"

	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/modelmgr"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
)

// Register adds the tools. They answer "unavailable" when the app has no model manager (svc.ModelManager is nil).
func Register(r *mcpkit.Registrar, svc *service.Services) {
	h := handlers{svc: svc}
	mcpkit.Read(r, "get_civitai_token_status",
		"Civitai のトークンが設定されているかと末尾の数文字（値は返さない）/ Whether a Civitai token is set, with its last characters. Never returns the token.",
		h.status)
	mcpkit.Write(r, "set_civitai_token",
		"Civitai のトークン（API キー）を保存または置き換える（カタログの requires_civitai_token のモデルなど、Civitai から直接取得するファイルに使う。civitai.com にだけ Authorization ヘッダーで送る）。OS のセキュアストレージに保存され、応答には含まれない / Store the optional Civitai API key (never echoed).",
		h.set, mcpkit.Idempotent())
	mcpkit.Destroy(r, "clear_civitai_token",
		"保存した Civitai のトークンを削除する（未設定でもエラーにならない）/ Remove the stored token.",
		h.clear, mcpkit.Idempotent())
}

type handlers struct{ svc *service.Services }

func (h handlers) mm() (*modelmanager.Service, error) {
	if h.svc.ModelManager == nil {
		return nil, &mcpkit.ToolError{Code: mcpkit.CodeUnavailable, Message: "モデルマネージャーはこのアプリでは使えません", Status: http.StatusServiceUnavailable}
	}
	return h.svc.ModelManager, nil
}

func statusOf(m *modelmanager.Service) (modelmgr.TokenStatus, error) {
	configured, last, err := m.Civitai.Status()
	return modelmgr.TokenStatus{Configured: configured, LastChars: last}, err
}

func (h handlers) status(_ context.Context, _ modelmgr.Input) (modelmgr.TokenStatus, error) {
	m, err := h.mm()
	if err != nil {
		return modelmgr.TokenStatus{}, err
	}
	return statusOf(m)
}

// TokenInput is the token to store.
type TokenInput struct {
	Token string `json:"token" jsonschema:"Civitai の API キー。応答には含まれない"`
}

func (h handlers) set(_ context.Context, in TokenInput) (modelmgr.TokenStatus, error) {
	m, err := h.mm()
	if err != nil {
		return modelmgr.TokenStatus{}, err
	}
	if err := m.Civitai.Set(in.Token); err != nil {
		return modelmgr.TokenStatus{}, modelmgr.MapError(err)
	}
	return statusOf(m)
}

func (h handlers) clear(_ context.Context, _ modelmgr.Input) (modelmgr.TokenStatus, error) {
	m, err := h.mm()
	if err != nil {
		return modelmgr.TokenStatus{}, err
	}
	if err := m.Civitai.Clear(); err != nil {
		return modelmgr.TokenStatus{}, modelmgr.MapError(err)
	}
	return statusOf(m)
}
