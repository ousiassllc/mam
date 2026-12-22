package modelmgr

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
	view "github.com/ousiassllc/mam/backend/internal/web/organisms/modelmgr"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/modelmgr/tokencard"
)

// missingTokens says which download tokens are not stored (a token whose store cannot be read is not said to be missing).
type missingTokens struct{ hf, civitai bool }

func tokensMissing(svc *modelmanager.Service) missingTokens {
	hasHF, hfErr := svc.HasHuggingFaceToken()
	hasCivitai, civitaiErr := svc.Civitai.Has()
	return missingTokens{hf: hfErr == nil && !hasHF, civitai: civitaiErr == nil && !hasCivitai}
}

// civitaiToken is the state of the Civitai token: whether it is set and its last characters, never the token.
func civitaiToken(svc *modelmanager.Service) tokencard.Token {
	configured, last, err := svc.Civitai.Status()
	if err != nil {
		return tokencard.Token{Unavailable: true}
	}
	return tokencard.Token{Configured: configured, LastChars: last}
}

// SetCivitaiToken stores the Civitai token (PUT /model-manager/civitai-token, field token) and answers with its state. The token is
// not in the answer, in a log or in a header.
func (h Handlers) SetCivitaiToken(c *gin.Context) {
	h.answerCivitaiToken(c, h.Svc.Civitai.Set(c.PostForm(view.FieldToken)), "トークンを保存しました")
}

// ClearCivitaiToken removes the Civitai token (DELETE /model-manager/civitai-token).
func (h Handlers) ClearCivitaiToken(c *gin.Context) {
	h.answerCivitaiToken(c, h.Svc.Civitai.Clear(), "トークンを削除しました")
}

func (h Handlers) answerCivitaiToken(c *gin.Context, err error, done string) {
	d := civitaiToken(h.Svc)
	status := http.StatusOK
	if err != nil {
		status, d.Error = refuse(c, err)
	} else {
		d.Notice = done
	}
	render(c, status, tokencard.Civitai(d))
}
