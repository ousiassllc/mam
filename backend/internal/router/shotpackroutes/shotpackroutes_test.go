package shotpackroutes_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/router"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/servicetest"
	"github.com/ousiassllc/mam/backend/internal/testenv"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
)

// app is the whole app over a database with one Project of two Shots that each have a Keyframe.
type app struct {
	t         *testing.T
	db        *repository.DB
	engine    http.Handler
	cookie    *http.Cookie
	token     string
	projectID string
	shots     []string
}

func newApp(t *testing.T) *app {
	t.Helper()
	testenv.Parallel(t)
	db := testdb.Open(t)
	svc := servicetest.New(t, service.Deps{DB: db, Credentials: credentialtest.New(), AssetsDir: t.TempDir()})
	a := &app{t: t, db: db, engine: router.New(svc, router.Options{})}
	rec := a.send(httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	for _, c := range rec.Result().Cookies() {
		if c.Name == middleware.CSRFCookieName {
			a.cookie = c
		}
	}
	m := regexp.MustCompile(`<meta name="csrf-token" content="([^"]+)"`).FindStringSubmatch(rec.Body.String())
	require.NotNil(t, a.cookie)
	require.Len(t, m, 2)
	a.token = m[1]

	p, err := svc.Projects.Create(t.Context(), service.CreateProjectInput{Content: "美容液の縦型15秒CMを作りたい"})
	require.NoError(t, err)
	a.projectID = p.ID
	view, err := svc.Plans.CreateScene(t.Context(), p.ID, service.SceneForm{Title: "Street"})
	require.NoError(t, err)
	for _, objective := range []string{"振り返る", "走り出す"} {
		made, err := svc.Plans.CreateShot(t.Context(), view.Scene.ID, service.ShotForm{Objective: objective, DurationSeconds: "4"})
		require.NoError(t, err)
		a.shots = append(a.shots, made.Shots[len(made.Shots)-1].ID)
	}
	for i, shotID := range a.shots {
		id := []string{"key1", "key2"}[i]
		a.exec(`INSERT INTO asset (id, project_id, type, file_path, mime_type, size_bytes) VALUES (?, ?, 'reference', ?, 'image/png', 1)`, id, p.ID, id+".png")
		a.exec(`UPDATE shot SET shot_spec = ? WHERE id = ?`, `{"references":[{"kind":"keyframe","asset_id":"`+id+`"}]}`, shotID)
	}
	return a
}

func (a *app) send(req *http.Request) *httptest.ResponseRecorder {
	req.Host, req.RemoteAddr = "127.0.0.1:8787", "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	a.engine.ServeHTTP(rec, req)
	return rec
}

func (a *app) htmx(method, path string, form url.Values) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	req.AddCookie(a.cookie)
	req.Header.Set(middleware.CSRFHeaderName, a.token)
	return a.send(req)
}

func (a *app) exec(q string, args ...any) {
	a.t.Helper()
	require.NoError(a.t, a.db.Write(context.Background(), func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	}))
}

func (a *app) frame(shot int, f frames.Frame) string {
	a.t.Helper()
	var raw string
	require.NoError(a.t, a.db.Reader().QueryRow(`SELECT shot_spec FROM shot WHERE id = ?`, a.shots[shot]).Scan(&raw))
	r, _ := frames.Find(domain.Shot{ShotSpec: []byte(raw)}.References(), f)
	return r.AssetID
}

func TestFrames_TheEndFrameIsTheNextShotsStartFrameAndCanBeRemoved(t *testing.T) {
	a := newApp(t)
	end := "/shots/" + a.shots[0] + "/frames/end"

	rec := a.htmx(http.MethodPut, end, url.Values{"source": {"next_shot"}})

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "終了フレームを外す")
	assert.Equal(t, "key2", a.frame(0, frames.End))
	assert.Equal(t, "key1", a.frame(0, frames.Start))
	var chosen bool
	require.NoError(t, a.db.Reader().QueryRow(`SELECT COUNT(*) FROM shot, json_each(shot.shot_spec, '$.references') r WHERE shot.id = ? AND r.value ->> 'chosen' = 1`, a.shots[0]).Scan(&chosen))
	assert.True(t, chosen, "the user's pick: a reference rebuild keeps it")

	rec = a.htmx(http.MethodDelete, end, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Empty(t, a.frame(0, frames.End))
}

func TestFrames_TheCardOfAFrameOffersItsActionsAndOtherImagesOfferNone(t *testing.T) {
	a := newApp(t)

	rec := a.htmx(http.MethodGet, "/projects/"+a.projectID+"/assets/key1/frames", nil)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "開始フレームを作り直す")
	assert.Contains(t, rec.Body.String(), "終了フレームを作る")
	assert.Contains(t, rec.Body.String(), "/shots/"+a.shots[0]+"/frames/end?card=start")

	// An end frame set from the card is shown under it: it has no card of its own.
	rec = a.htmx(http.MethodPut, "/shots/"+a.shots[0]+"/frames/end?card=start", url.Values{"source": {"next_shot"}})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "/assets/key2")

	rec = a.htmx(http.MethodGet, "/projects/"+a.projectID+"/assets/nope/frames", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Body.String())
}

func TestFrames_Refusals(t *testing.T) {
	a := newApp(t)

	last := a.htmx(http.MethodPut, "/shots/"+a.shots[1]+"/frames/end", url.Values{"source": {"next_shot"}})
	assert.Equal(t, http.StatusUnprocessableEntity, last.Code, "there is no next Shot")
	assert.Equal(t, http.StatusNotFound, a.htmx(http.MethodDelete, "/shots/nope/frames/end", nil).Code)
	a.exec(`UPDATE shot SET state = ? WHERE id = ?`, string(domain.ShotGenerating), a.shots[0])
	busy := a.htmx(http.MethodPut, "/shots/"+a.shots[0]+"/frames/end", url.Values{"source": {"next_shot"}})
	assert.Equal(t, http.StatusConflict, busy.Code)
	assert.Empty(t, a.frame(0, frames.End))
}
