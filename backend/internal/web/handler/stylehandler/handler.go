// Package stylehandler answers the "演出プリセット" section of the settings screen of a Project.
package stylehandler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/service/stylesvc"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/handler/failure"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/styleform"
)

// Register adds GET (the section) and PUT (save) /projects/:id/style-preset.
func Register(engine *gin.Engine, svc *stylesvc.Service) {
	const path = "/projects/:id/style-preset"
	engine.GET(path, func(c *gin.Context) {
		v, err := svc.Get(c.Request.Context(), c.Param("id"))
		respond(c, v, err)
	})
	engine.PUT(path, func(c *gin.Context) {
		value, ok := c.GetPostForm("style_preset")
		if !ok {
			respond(c, stylesvc.View{}, stylesvc.ErrInvalidPreset)
			return
		}
		v, err := svc.Set(c.Request.Context(), c.Param("id"), stylepreset.Setting(value))
		respond(c, v, err)
	})
}

func respond(c *gin.Context, v stylesvc.View, err error) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	component := styleform.Form(c.Param("id"), v.Setting, v.Preset)
	status := http.StatusOK
	if err != nil {
		var message string
		switch {
		case errors.Is(err, stylesvc.ErrNotFound):
			status, message = http.StatusNotFound, "プロジェクトが見つかりません"
		case errors.Is(err, stylesvc.ErrInvalidPreset):
			status, message = http.StatusUnprocessableEntity, err.Error()
		default:
			status, message = failure.Fallback(err)
			_ = c.Error(err)
		}
		middleware.ToastOnly(c)
		component = atoms.ErrorAlertOOB(message)
	}
	c.Status(status)
	if err := component.Render(c.Request.Context(), c.Writer); err != nil {
		_ = c.Error(err)
	}
}
