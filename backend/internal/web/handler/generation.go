package handler

import (
	"net/http"
	"strconv"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/web/molecules"
)

// shotAction answers with the Shot card act returns.
func shotAction(status int, act func(c *gin.Context) (service.ShotFragment, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		frag, err := act(c)
		if err != nil {
			toast(c, err)
			return
		}
		render(c, status, molecules.ShotCard(shotCardData(frag)))
	}
}

// GenerateShot starts the generation of a Shot (POST /shots/:id/generate): 202 with the GENERATING card, progress on /ws/shots/:id.
func GenerateShot(svc *service.GenerationService) gin.HandlerFunc {
	return shotAction(http.StatusAccepted, func(c *gin.Context) (service.ShotFragment, error) {
		return svc.GenerateShot(c.Request.Context(), c.Param("id"), c.PostForm("additional_instruction"))
	})
}

// GenerateCandidates starts Prompt Candidate Generation for a Shot (POST /shots/:id/generate/candidates), like GenerateShot.
func GenerateCandidates(svc *service.GenerationService) gin.HandlerFunc {
	return shotAction(http.StatusAccepted, func(c *gin.Context) (service.ShotFragment, error) {
		return svc.GenerateCandidates(c.Request.Context(), c.Param("id"), c.PostForm("additional_instruction"))
	})
}

// BuildReferencePack starts the (re)generation of the Reference Pack of a Shot (POST /shots/:id/reference-pack), like GenerateShot.
func BuildReferencePack(svc *service.GenerationService) gin.HandlerFunc {
	return shotAction(http.StatusAccepted, func(c *gin.Context) (service.ShotFragment, error) {
		return svc.BuildReferencePack(c.Request.Context(), c.Param("id"))
	})
}

// CancelGeneration cancels the generation of a Shot (POST /shots/:id/generate/cancel): the card comes back in PLANNING.
func CancelGeneration(svc *service.GenerationService) gin.HandlerFunc {
	return shotAction(http.StatusOK, func(c *gin.Context) (service.ShotFragment, error) {
		if _, err := svc.Cancel(c.Request.Context(), c.Param("id")); err != nil {
			return service.ShotFragment{}, err
		}
		return svc.Shot(c.Request.Context(), c.Param("id"))
	})
}

func shotCardData(f service.ShotFragment) molecules.ShotCardData {
	return molecules.ShotCardData{ProjectID: f.ProjectID, Shot: f.Shot, Storyboard: f.Storyboard, Takes: f.Takes, Selected: f.Selected, Repairable: f.Repairable, Judgeable: f.Judgeable, Candidates: f.Candidates, Queued: f.Queued}
}

// takeActionCard is the card that answers a Take button, drawn as selected only if the one it replaces was: the button says so in
// "selected" (in the query of a DELETE, the body of a POST). Without it the Shot is the selected one, as the service reports.
func takeActionCard(c *gin.Context, f service.ShotFragment) molecules.ShotCardData {
	d := shotCardData(f)
	raw, ok := c.GetQuery(molecules.SelectedParam)
	if !ok {
		raw, ok = c.GetPostForm(molecules.SelectedParam)
	}
	if selected, err := strconv.ParseBool(raw); ok && err == nil {
		d.Selected = selected
	}
	return d
}

// ShotProgress streams the progress of a Shot (WebSocket /ws/shots/:id); the first message is "idle" when nothing is running.
func ShotProgress(svc *service.GenerationService) gin.HandlerFunc {
	return func(c *gin.Context) {
		events, cancel, err := svc.SubscribeShot(c.Request.Context(), c.Param("id"))
		if err != nil {
			status, _ := statusOf(c, err)
			c.AbortWithStatus(status)
			return
		}
		defer cancel()
		streamEvents(c, events)
	}
}

// streamEvents upgrades to a WebSocket and writes every event of the channel as JSON until the client goes away.
func streamEvents[T any](c *gin.Context, events <-chan T) {
	// Accept checks that Origin matches Host, so only pages served by this app can connect.
	conn, err := websocket.Accept(c.Writer, c.Request, nil)
	if err != nil {
		return // Accept has already answered the request
	}
	defer func() { _ = conn.CloseNow() }()
	ctx := conn.CloseRead(c.Request.Context()) // cancelled when the client goes away
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-events:
			if err := wsjson.Write(ctx, conn, e); err != nil {
				return
			}
		}
	}
}
