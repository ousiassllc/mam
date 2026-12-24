// Package suppliedphotos answers the "支給写真の扱い" section of the settings screen of a Project.
package suppliedphotos

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
	service "github.com/ousiassllc/mam/backend/internal/service/suppliedphotos"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/handler/failure"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
	form "github.com/ousiassllc/mam/backend/internal/web/organisms/suppliedphotos"
)

// Register adds GET (the section) and PUT (save) /projects/:id/supplied-photos.
func Register(engine *gin.Engine, svc *service.Service) {
	const path = "/projects/:id/supplied-photos"
	engine.GET(path, func(c *gin.Context) {
		mode, err := svc.Mode(c.Request.Context(), c.Param("id"))
		respond(c, mode, err)
	})
	engine.PUT(path, func(c *gin.Context) {
		mode := supplied.Mode(c.PostForm("supplied_photo_mode"))
		respond(c, mode, svc.SetMode(c.Request.Context(), c.Param("id"), mode))
	})
}

func respond(c *gin.Context, mode supplied.Mode, err error) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	component := form.Form(c.Param("id"), mode)
	status := http.StatusOK
	if err != nil {
		var message string
		switch {
		case errors.Is(err, service.ErrNotFound):
			status, message = http.StatusNotFound, "プロジェクトが見つかりません"
		case errors.Is(err, service.ErrInvalidMode):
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
