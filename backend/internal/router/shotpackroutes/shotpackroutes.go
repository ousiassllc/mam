// Package shotpackroutes registers the routes of the Reference Pack of a Shot and of its start and end frame (Issue #1303; spec/api/endpoints.md §2.11). They live outside router
// so that router stays inside its line limit; router.New calls Register.
package shotpackroutes

import (
	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/web/handler"
	"github.com/ousiassllc/mam/backend/internal/web/handler/framehandler"
)

// Register adds the routes (the actions are behind the CSRF middleware like every action).
func Register(engine *gin.Engine, svc *service.Services) {
	engine.POST("/shots/:id/references", handler.PinReference(svc.Reference))
	engine.POST("/shots/:id/reference-pack", handler.BuildReferencePack(svc.Generation))
	engine.GET("/projects/:id/assets/:assetId/frames", framehandler.Card(svc))
	engine.GET("/shots/:id/frames", framehandler.Get(svc))
	engine.POST("/shots/:id/frames/:frame", framehandler.Make(svc))
	engine.PUT("/shots/:id/frames/:frame", framehandler.Put(svc))
	engine.DELETE("/shots/:id/frames/:frame", framehandler.Delete(svc))
}
