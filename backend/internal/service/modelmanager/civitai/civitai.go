// Package civitai is what the model manager does for the files of the catalog that are fetched from Civitai itself (Issue #1282): the
// optional Civitai token, the rules their download follows and the words for a download Civitai refuses
// (spec/architecture/model-manager/model-manager-civitai.md). The screen, the MCP tools, the chat and the refusal of
// modelmanager.Service.InstallModel say the same thing, so the words are here. It is a package of its own because package
// modelmanager is at its size limit.
package civitai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/httpclient"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/fetch"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/accesstoken"
	"github.com/ousiassllc/mam/backend/internal/service/modelsettings"
)

// Provider is the credential.Store provider of the optional Civitai token.
const Provider = "civitai"

// The production host of the download API, the one host that gets the token.
const (
	apiHost     = "civitai.com"
	defaultBase = "https://" + apiHost
	downloadAPI = "/api/download/models/"
)

// TokenSection is where the token is entered on the screen: the card "Civitai のトークン" of the model manager.
const TokenSection = "/model-manager/hf-external#mm-civitai"

// NoToken is what a model that needs the token says while none is stored.
const NoToken = "このモデルの取得には Civitai のトークン（API キー）が要ります。モデルマネージャーの「Civitai のトークン（任意）」の区画（" +
	TokenSection + "）でトークンを設定してください（MCP では set_civitai_token）"

// Options replace the parts of a download a test replaces; the zero value is civitai.com.
type Options struct {
	// Client sends the requests. Nil selects fetch.NewClient, which takes the token off a redirect.
	Client httpclient.Doer
}

// Source is the Civitai side of the model manager: the token (saved, replaced, removed and told as of accesstoken.Token) and the
// downloads that carry it.
type Source struct {
	accesstoken.Token
	o Options
}

// New returns the Source that keeps the token in keys.
func New(keys credential.Store, o Options) *Source {
	return &Source{Token: accesstoken.Token{Keys: keys, Provider: Provider}, o: o}
}

// owns reports whether fileURL is a file of Civitai's download API.
func owns(fileURL string) bool { return strings.HasPrefix(fileURL, defaultBase+downloadAPI) }

// Download is how the file at fileURL is fetched: base itself for a file of elsewhere, and for a file of Civitai base with Civitai's
// hosts, its redirect rules and the Civitai token, which goes to civitai.com alone (never the Hugging Face token, never a `?token=`).
func (s *Source) Download(fileURL string, base fetch.Options) fetch.Options {
	if owns(fileURL) {
		base.Client, base.CheckURL, base.AuthHost, base.Token = s.o.Client, fetch.CivitaiAllowedURL, apiHost, s.Value
	}
	return base
}

func refuse(msg string) error { return &modelsettings.InvalidError{Message: msg} }

// RequireToken is the first check of an install of a model that needs the token: none stored is NoToken (*InvalidError).
func (s *Source) RequireToken(m catalog.Model) error {
	if !m.RequiresCivitaiToken {
		return nil
	}
	ok, err := s.Has()
	if err != nil {
		return err
	}
	if !ok {
		return refuse(NoToken)
	}
	return nil
}

// CheckAccess is the last check before the job is made: the first byte of every required file of the model on Civitai that the
// job will fetch (inPlace says which are there already) shows whether Civitai lets it be had (with the stored token, if there is one; a creator can ask for a login on any file). A refusal, a file
// that is gone, a rate limit, a failing server and a network failure are all an *InvalidError that says which. base carries the
// options of the downloads.
func (s *Source) CheckAccess(ctx context.Context, m catalog.Model, base fetch.Options, inPlace func(catalog.File) bool) error {
	for _, f := range m.Files {
		if f.Optional || !owns(f.URL) || inPlace(f) {
			continue
		}
		err := fetch.Probe(ctx, f.URL, s.Download(f.URL, base))
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var he *fetch.HTTPError
		if errors.As(err, &he) {
			return refuse(s.explain(f.URL, he.Status))
		}
		return refuse("Civitai に接続できませんでした（" + err.Error() + "）。ネットワークの状態を確かめて、やり直してください")
	}
	return nil
}

// Denied is the message for a download of a file of Civitai that was refused after the job was queued (the token was cleared or
// revoked, or the creator changed who may download): the same words as the check before the job. ok is false for anything else.
func (s *Source) Denied(ctx context.Context, fileURL string, err error) (msg string, ok bool) {
	var he *fetch.HTTPError
	if ctx.Err() != nil || !owns(fileURL) || !errors.As(err, &he) || (he.Status != http.StatusUnauthorized && he.Status != http.StatusForbidden) {
		return "", false
	}
	return s.explain(fileURL, he.Status), true
}

// explain words Civitai's answer status for the file at fileURL.
func (s *Source) explain(fileURL string, status int) string {
	page := modelPage(fileURL)
	switch status {
	case http.StatusUnauthorized:
		if ok, err := s.Has(); err == nil && !ok {
			return NoToken
		}
		return "Civitai がこのファイルの取得を認めませんでした（HTTP 401。トークンが無効か期限切れ、または作者がダウンロードを止めています）。モデルのページ（" +
			page + "）を確かめ、「Civitai のトークン（任意）」の区画（" + TokenSection + "）でトークンを保存し直してください"
	case http.StatusForbidden:
		return "このファイルは取得できません（HTTP 403。早期アクセス・有料・トークンの権限不足などです）。モデルのページ（" + page +
			"）で条件を確かめてください。トークンは「Civitai のトークン（任意）」の区画（" + TokenSection + "）で設定し直せます"
	case http.StatusNotFound, http.StatusGone:
		return fmt.Sprintf("Civitai にこのファイルが見つかりません（HTTP %d）。削除されたか、公開が終わった可能性があります（%s）", status, page)
	case http.StatusTooManyRequests:
		return "Civitai のダウンロードの上限に達しました。しばらく待ってからやり直してください"
	}
	return fmt.Sprintf("Civitai が応答できません（HTTP %d）。しばらく待ってからやり直してください", status)
}

// modelPage is the page of the model version whose file is at fileURL.
func modelPage(fileURL string) string {
	u, err := url.Parse(fileURL)
	if err != nil {
		return defaultBase
	}
	return defaultBase + "/model-versions/" + strings.TrimPrefix(u.Path, downloadAPI)
}
