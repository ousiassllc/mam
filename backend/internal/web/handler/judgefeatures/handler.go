// Package judgefeatures answers the "Judge と Repair の拡張" section of the settings screen of a Project.
package judgefeatures

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/domain/judgefeature"
	service "github.com/ousiassllc/mam/backend/internal/service/judgefeatures"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/handler/failure"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
	form "github.com/ousiassllc/mam/backend/internal/web/organisms/judgefeatures"
)

// Register adds GET (the section) and PUT (save) /projects/:id/judge-features.
func Register(engine *gin.Engine, svc *service.Service) {
	const path = "/projects/:id/judge-features"
	engine.GET(path, func(c *gin.Context) {
		f, err := svc.Get(c.Request.Context(), c.Param("id"))
		respond(c, f, err)
	})
	engine.PUT(path, func(c *gin.Context) {
		f, err := svc.Set(c.Request.Context(), c.Param("id"), judgefeature.Features{
			AudioJudge: c.PostForm("audio_judge") != "", Replan: c.PostForm("replan") != "", RepairMemory: c.PostForm("repair_memory") != "",
		})
		respond(c, f, err)
	})
}

func respond(c *gin.Context, f judgefeature.Features, err error) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	component := form.Form(c.Param("id"), f)
	status := http.StatusOK
	if err != nil {
		var message string
		if errors.Is(err, service.ErrNotFound) {
			status, message = http.StatusNotFound, "プロジェクトが見つかりません"
		} else {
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
