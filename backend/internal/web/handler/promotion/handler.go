// Package promotion answers draft generation (Issue #1305): the setting of a Project's settings screen and the promotion panel of the Take
// comparison.
package promotion

import (
	"net/http"

	"github.com/a-h/templ"
	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	service "github.com/ousiassllc/mam/backend/internal/service/promotion"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/handler/failure"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
	view "github.com/ousiassllc/mam/backend/internal/web/organisms/promotion"
)

// Register adds GET and PUT /projects/:id/draft-generation and GET and POST /shots/:id/promotion.
func Register(engine *gin.Engine, svc *service.Service) {
	const setting, shot = "/projects/:id/draft-generation", "/shots/:id/promotion"
	engine.GET(setting, func(c *gin.Context) {
		s, err := svc.Setting(c.Request.Context(), c.Param("id"))
		respond(c, view.Form(s), err)
	})
	engine.PUT(setting, func(c *gin.Context) {
		s, err := svc.SetEnabled(c.Request.Context(), c.Param("id"), c.PostForm("draft_generation") == "on")
		respond(c, view.Form(s), err)
	})
	engine.GET(shot, func(c *gin.Context) {
		s, err := svc.Shot(c.Request.Context(), c.Param("id"))
		respond(c, view.Panel(s, ""), err)
	})
	engine.POST(shot, func(c *gin.Context) {
		ctx := c.Request.Context()
		method := draft.Method(c.PostForm("method"))
		_, err := svc.Promote(ctx, service.Request{TakeID: c.PostForm("take_id"), ShotID: c.Param("id"), Method: method, Interpolate: c.PostForm("interpolate") == "on"})
		if err != nil {
			respond(c, nil, err)
			return
		}
		s, err := svc.Shot(ctx, c.Param("id"))
		respond(c, view.Panel(s, method.Label()+"で仕上げを始めました。終わるとチャットに届きます。このページを読み込み直すと結果が見えます。"), err)
	})
}

// respond renders the component, or the toast of err.
func respond(c *gin.Context, component templ.Component, err error) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	status := http.StatusOK
	if err != nil {
		var message string
		status, message = failure.Fallback(err)
		_ = c.Error(err)
		middleware.ToastOnly(c)
		component = atoms.ErrorAlertOOB(message)
	}
	c.Status(status)
	if err := component.Render(c.Request.Context(), c.Writer); err != nil {
		_ = c.Error(err)
	}
}
