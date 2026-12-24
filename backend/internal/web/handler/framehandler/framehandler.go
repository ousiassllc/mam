// Package framehandler holds the handlers of the start and end frame of a Shot (Issue #1303; spec/api/endpoints.md §2.11): the panel of the Shot Inspector and of the chat card,
// and its actions. Every action answers with the panel. It is a package of its own because handler is at its size limit.
package framehandler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/framesvc"
	"github.com/ousiassllc/mam/backend/internal/web/handler"
	"github.com/ousiassllc/mam/backend/internal/web/handler/settings/settingshttp"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/shotinspector/framepanel"
)

func data(v framesvc.View, card frames.Frame) framepanel.Data {
	if !card.Valid() {
		card = ""
	}
	return framepanel.Data{
		ShotID: v.ShotID, ProjectID: v.ProjectID, References: v.References, Library: v.Library, Card: card,
		Busy: !v.State.CanPinReference(),
	}
}

// show answers with the panel of the Shot as it is now.
func show(c *gin.Context, svc *service.Services, status int, shotID string, card frames.Frame) {
	v, err := svc.Reference.Frames.Get(c.Request.Context(), shotID)
	if errors.Is(err, framesvc.ErrNotFound) {
		err = service.ErrNotFound
	}
	if err != nil {
		handler.Toast(c, err)
		return
	}
	settingshttp.NoStore(c)
	settingshttp.Render(c, status, framepanel.Section(data(v, card)))
}

// Get answers the panel (GET /shots/:id/frames?card=).
func Get(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) { show(c, svc, http.StatusOK, c.Param("id"), frames.Frame(c.Query("card"))) }
}

// Card answers the panel under the card of an image (GET /projects/:id/assets/:assetId/frames): nothing when the image is not a frame of a Shot of the Project.
func Card(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		shotID, f, ok, err := svc.Reference.Frames.OfImage(c.Request.Context(), c.Param("id"), c.Param("assetId"))
		switch {
		case err != nil:
			handler.Toast(c, err)
		case !ok:
			c.Data(http.StatusOK, "text/html; charset=utf-8", nil)
		default:
			show(c, svc, http.StatusOK, shotID, f)
		}
	}
}

// Make starts (re)making the frame (POST /shots/:id/frames/:frame): 202 with the panel of the Shot being generated.
func Make(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		f := frames.Frame(c.Param("frame"))
		if !f.Valid() {
			handler.Toast(c, service.ErrNotFound)
			return
		}
		if _, err := svc.Generation.BuildFrame(c.Request.Context(), c.Param("id"), f); err != nil {
			handler.Toast(c, err)
			return
		}
		show(c, svc, http.StatusAccepted, c.Param("id"), frames.Frame(c.Query("card")))
	}
}

// Put replaces the frame with an image that exists (PUT /shots/:id/frames/:frame; form source, reference_id).
func Put(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		set(c, svc, framesvc.Change{Frame: frames.Frame(c.Param("frame")), Source: framesvc.Source(c.PostForm("source")), ReferenceID: c.PostForm("reference_id")})
	}
}

// Delete removes the end frame (DELETE /shots/:id/frames/:frame).
func Delete(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		set(c, svc, framesvc.Change{Frame: frames.Frame(c.Param("frame")), Source: framesvc.SourceNone})
	}
}

func set(c *gin.Context, svc *service.Services, change framesvc.Change) {
	v, err := svc.Reference.SetFrame(c.Request.Context(), c.Param("id"), change)
	if err != nil {
		handler.Toast(c, err)
		return
	}
	settingshttp.Render(c, http.StatusOK, framepanel.Section(data(v, frames.Frame(c.Query("card")))))
}
