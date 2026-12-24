// Package varianthandler holds the handlers of the "複数案" page (Issue #1302; spec/api/endpoints.md). It is a package of its own
// because handler is at its size limit.
package varianthandler

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/apperr/errmap"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/variantsvc"
	"github.com/ousiassllc/mam/backend/internal/web/handler/settings/settingshttp"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/variants"
	"github.com/ousiassllc/mam/backend/internal/web/pages"
)

// Page shows the patterns of the Project (GET /projects/:id/variants): the fragment for HTMX, else the whole page.
func Page(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		p, err := svc.Projects.Get(c.Request.Context(), id)
		if errors.Is(err, service.ErrNotFound) {
			c.String(http.StatusNotFound, "Project が見つかりません")
			return
		}
		if err != nil {
			fail(c, err)
			return
		}
		// choose=1 is the estimate panel's selection: nothing checked then means no pattern, not every one.
		var chosen []string
		if c.Query("choose") != "" {
			chosen = append([]string{}, c.QueryArray("variant_id")...)
		}
		d, err := data(c, svc.Variants, id, chosen)
		if err != nil {
			fail(c, err)
			return
		}
		settingshttp.NoStore(c)
		c.Header("Vary", "HX-Request, HX-History-Restore-Request")
		if c.GetHeader("HX-Request") == "true" && c.GetHeader("HX-History-Restore-Request") != "true" {
			settingshttp.Render(c, http.StatusOK, variants.View(d))
			return
		}
		settingshttp.Render(c, http.StatusOK, pages.VariantsPage(middleware.CSRFToken(c), p, d))
	}
}

// Propose proposes count patterns (POST /projects/:id/variants).
func Propose(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		count, _ := strconv.Atoi(c.PostForm("count")) // empty or unreadable: the default
		_, err := svc.Variants.Propose(c.Request.Context(), c.Param("id"), count)
		answer(c, svc.Variants, err)
	}
}

// Generate generates the checked patterns, or with mode=all every pattern as a submission set (POST /projects/:id/variants/generate).
func Generate(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		all := c.PostForm("mode") == "all"
		ids := c.PostFormArray("variant_id")
		if all {
			ids = nil
		} else if len(ids) == 0 {
			settingshttp.Toast(c, http.StatusUnprocessableEntity, "生成する案を選んでください")
			return
		}
		_, err := svc.Variants.Generate(c.Request.Context(), c.Param("id"), ids, all)
		answer(c, svc.Variants, err)
	}
}

// Confirm starts the generation of the estimate of the form's token (POST /projects/:id/variants/confirm).
func Confirm(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		_, err := svc.Variants.Confirm(c.Request.Context(), c.Param("id"), c.PostFormArray("variant_id"), c.PostForm("token"))
		answer(c, svc.Variants, err)
	}
}

// Thumbnail serves the thumbnail of a pattern's video (GET /projects/:id/variants/:variantId/thumbnail).
func Thumbnail(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		path, err := svc.Variants.Thumbnail(c.Request.Context(), c.Param("id"), c.Param("variantId"))
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		c.File(path)
	}
}

// Export streams the submission set (GET /projects/:id/variants/export.zip).
func Export(svc *service.Services) gin.HandlerFunc {
	return func(c *gin.Context) {
		z, err := svc.Variants.Submission(c.Request.Context(), c.Param("id"))
		if err != nil {
			fail(c, err)
			return
		}
		c.Header("Content-Type", variantsvc.ContentType)
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": z.Name}))
		c.Status(http.StatusOK)
		if err := z.Write(io.Writer(c.Writer)); err != nil {
			// The status is out: drop the connection so that a cut archive does not look like a finished download.
			_ = c.Error(err)
			panic(http.ErrAbortHandler)
		}
	}
}

// data is the view and, when a pattern waits for the confirmation, its estimate of the patterns chosen (nil: every one).
func data(c *gin.Context, svc *variantsvc.Service, id string, chosen []string) (variants.Data, error) {
	view, err := svc.View(c.Request.Context(), id)
	if err != nil {
		return variants.Data{}, err
	}
	d := pageData(view)
	if len(view.Items) == 0 {
		return d, nil
	}
	e, err := svc.Estimate(c.Request.Context(), view.ProjectID, chosen)
	var refusal *variantsvc.Refusal
	if errors.As(err, &refusal) && refusal.Invalid { // a chosen pattern was confirmed meanwhile
		chosen = nil
		e, err = svc.Estimate(c.Request.Context(), view.ProjectID, nil)
	}
	if errors.Is(err, variantsvc.ErrUnavailable) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	// A local plan costs nothing and needs no confirmation: the panel would ask for one.
	paid := e.OverBudget != ""
	for _, l := range e.Lines {
		paid = paid || !l.Failed && (l.USD > 0 || l.Unknown)
		d.Busy = d.Busy || l.Included && !l.Planned
	}
	if paid {
		d.Estimate = estimateData(e)
		if chosen != nil {
			d.Selection = url.Values{"choose": {"1"}, "variant_id": chosen}.Encode()
		}
	}
	return d, nil
}

func pageData(v variantsvc.View) variants.Data {
	d := variants.Data{ProjectID: v.ProjectID, Busy: v.Busy(), Items: make([]variants.Item, len(v.Items))}
	for i, it := range v.Items {
		d.Items[i] = variants.Item{
			VariantID: it.VariantID, Label: it.Label, Angle: it.Angle, Hook: it.Hook, Intent: it.Intent, Doc: it.Doc, Phase: variants.Phase(it.Phase),
			ProjectID: it.ProjectID, Shots: it.Shots, ShotsDone: it.ShotsDone, QueuedJobs: it.QueuedJobs, GPUWaiting: it.GPUWaiting,
			ExportID: it.ExportID, ExportError: it.ExportError, AutoExport: it.AutoExport,
		}
	}
	return d
}

func estimateData(e variantsvc.Estimate) *variants.Estimate {
	d := &variants.Estimate{TotalUSD: e.TotalUSD, Unknown: e.Unknown, Ready: e.Ready, AvailableUSD: e.AvailableUSD, OverBudget: e.OverBudget, Token: e.Token}
	for _, l := range e.Lines {
		d.Lines = append(d.Lines, variants.EstimateLine{
			VariantID: l.VariantID, Label: l.Label, Angle: l.Angle, Earlier: l.Earlier, Included: l.Included, Failed: l.Failed,
			Planned: l.Planned, Shots: l.Shots, Takes: l.Takes, USD: l.USD, AudioUSD: l.AudioUSD, Unknown: l.Unknown,
		})
	}
	return d
}

// answer redraws the page's body after an operation, or tells why it was refused.
func answer(c *gin.Context, svc *variantsvc.Service, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	d, err := data(c, svc, c.Param("id"), nil)
	if err != nil {
		fail(c, err)
		return
	}
	settingshttp.Render(c, http.StatusOK, variants.View(d))
}

func fail(c *gin.Context, err error) {
	var refusal *variantsvc.Refusal
	switch {
	case errors.Is(err, variantsvc.ErrNotFound):
		settingshttp.Toast(c, http.StatusNotFound, "Project または案が見つかりません")
	case errors.Is(err, variantsvc.ErrUnavailable):
		settingshttp.Toast(c, http.StatusServiceUnavailable, "LLM または生成モデルが設定されていないため使えません")
	case errors.As(err, &refusal) && refusal.Invalid:
		settingshttp.Toast(c, http.StatusUnprocessableEntity, refusal.Message)
	case errors.As(err, &refusal):
		settingshttp.Toast(c, http.StatusConflict, refusal.Message)
	default:
		_ = c.Error(err)
		if e := errmap.Explain(err); e.Code != apperr.CodeUnknown { // the LLM's failure: cause and remedy
			v := e.View(apperr.LangJa)
			settingshttp.Toast(c, e.Status(), v.Sentence(apperr.LangJa))
			return
		}
		settingshttp.Toast(c, http.StatusInternalServerError, "内部エラーが発生しました")
	}
}
