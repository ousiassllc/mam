// Package variantroutes registers the routes of the "複数案" page (Issue #1302).
package variantroutes

import (
	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/web/handler/varianthandler"
)

// Register adds the routes.
func Register(engine *gin.Engine, services *service.Services) {
	engine.GET("/projects/:id/variants", varianthandler.Page(services))
	engine.POST("/projects/:id/variants", varianthandler.Propose(services))
	engine.POST("/projects/:id/variants/generate", varianthandler.Generate(services))
	engine.POST("/projects/:id/variants/confirm", varianthandler.Confirm(services))
	engine.GET("/projects/:id/variants/export.zip", varianthandler.Export(services))
	engine.GET("/projects/:id/variants/:variantId/thumbnail", varianthandler.Thumbnail(services))
}
