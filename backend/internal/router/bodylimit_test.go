package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/router"
	"github.com/ousiassllc/mam/backend/internal/router/settingsroutes"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/gentesttest"
	"github.com/ousiassllc/mam/backend/internal/service/servicetest"
	"github.com/ousiassllc/mam/backend/internal/testenv"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
)

// countReader counts bytes a handler pulls from the body.
type countReader struct {
	r io.Reader
	n int
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestBodyLimit_OversizedJSONAndFormAre413(t *testing.T) {
	a := newApp(t)
	id := a.createProject("美容液の縦型15秒CMを作りたい")
	filler := strings.Repeat("a", middleware.MaxBodyBytes)

	rec := a.request(http.MethodPut, "/edit-timelines/tl1", []byte(`{"clips":[],"pad":"`+filler+`"}`), "application/json", false)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "送信内容が大きすぎます")

	// A urlencoded form over the limit is refused, not read as an empty form.
	rec = a.request(http.MethodPost, "/projects/"+id+"/edit/rough-cut", []byte("branch_id="+filler), "application/x-www-form-urlencoded", false)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
}

// A multipart Content-Type does not lift the cap on routes that do not upload. The body is refused
// before it is parsed, so it is neither buffered nor spilled to a temp file.
func TestBodyLimit_OversizedMultipartOnNonUploadRoutesIs413Unread(t *testing.T) {
	a := newSerialApp(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	payload := bytes.Repeat([]byte("a"), middleware.MaxBodyBytes+1)

	for _, target := range []struct{ method, path string }{
		{http.MethodPut, "/edit-timelines/tl1"},
		{http.MethodPost, "/shots/shot1/branch"},
	} {
		body := &countReader{r: bytes.NewReader(payload)}
		req := httptest.NewRequest(target.method, target.path, body)
		req.ContentLength = int64(len(payload))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=----mam")
		req.AddCookie(a.cookie)
		req.Header.Set(middleware.CSRFHeaderName, a.token)
		rec := do(a.engine, req)
		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, "%s %s: %s", target.method, target.path, rec.Body.String())
		assert.Zero(t, body.n, "%s %s read the body", target.method, target.path)
	}
	entries, err := os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, entries, "the oversized body was not spilled to a temp file")
}

// newGentestApp is an app that has the generation test (its routes are registered only when the app sets Gentest).
func newGentestApp(t *testing.T) *app {
	t.Helper()
	testenv.Parallel(t)
	rig := gentesttest.New(t)
	svc := servicetest.New(t, service.Deps{DB: rig.DB, Credentials: credentialtest.New()})
	settings := settingsroutes.New(t.TempDir()+"/llm.json", false, t.TempDir()+"/m.json", false)
	settings.Gentest = rig.Svc
	engine := router.New(svc, router.Options{Settings: settings})
	a := &app{t: t, db: rig.DB, engine: engine, svc: svc}
	a.cookie, a.token = bootstrap(t, engine)
	return a
}

// The inpaint estimate and the face swap upload pictures (up to gentest.MaxImageBytes each), so a multipart body over
// MaxBodyBytes must reach their handlers: the picture is no picture (or the form lacks a name or the node screen), so
// each refuses it itself with 422, not with the 413 of MaxBody. The "open in ComfyUI" button sends the whole compose
// form (multipart, with the input images) to its route; the recipe save button posts urlencoded, but its handler reads
// the same bounded form, so a multipart post to it is listed too.
func TestBodyLimit_ImageUploadRoutesOfGenerationTestTakeBodiesOverTheCap(t *testing.T) {
	a := newGentestApp(t)
	big := bytes.Repeat([]byte("a"), middleware.MaxBodyBytes+1)
	for _, target := range []struct {
		path   string
		fields []string
	}{
		{"/generation-test/inpaint/estimate", []string{"source", "mask"}},
		{"/generation-test/results/missing/face-swap", []string{"face"}},
		{"/generation-test/recipes", []string{"upload"}},
		{"/generation-test/comfy/open", []string{"upload"}},
	} {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for _, field := range target.fields {
			part, err := w.CreateFormFile(field, field+".png")
			require.NoError(t, err)
			_, err = part.Write(big)
			require.NoError(t, err)
		}
		require.NoError(t, w.Close())
		rec := a.request(http.MethodPost, target.path, buf.Bytes(), w.FormDataContentType(), true)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s: %s", target.path, regexp.MustCompile(`<[^>]*>`).ReplaceAllString(rec.Body.String(), ""))
	}
}

// An upload route is exempt from the cap only for the multipart body its handler limits itself: a
// urlencoded body on POST /projects/:id/messages is capped like any other route.
func TestBodyLimit_OversizedUrlencodedOnUploadRouteIs413Unread(t *testing.T) {
	a := newApp(t)
	id := a.createProject("美容液の縦型15秒CMを作りたい")
	payload := []byte("content=" + strings.Repeat("a", middleware.MaxBodyBytes))

	body := &countReader{r: bytes.NewReader(payload)}
	req := httptest.NewRequest(http.MethodPost, "/projects/"+id+"/messages", body)
	req.ContentLength = int64(len(payload))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(a.cookie)
	req.Header.Set(middleware.CSRFHeaderName, a.token)
	rec := do(a.engine, req)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
	assert.Zero(t, body.n, "the body was read")

	// Chunked (unknown length): the limit still stops the read.
	req = httptest.NewRequest(http.MethodPost, "/projects/"+id+"/messages", io.NopCloser(bytes.NewReader(payload)))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(a.cookie)
	req.Header.Set(middleware.CSRFHeaderName, a.token)
	rec = do(a.engine, req)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
}

func TestWebSocket_SendsNotificationsOnlyNoBodies(t *testing.T) {
	a := newApp(t)
	id := a.createProject("動画を作りたい")
	server := httptest.NewServer(a.engine)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/ws/projects/"+id, nil)
	require.NoError(t, err)
	defer func() { _ = conn.CloseNow() }()

	rec := a.form(http.MethodPost, "/projects/"+id+"/messages", url.Values{"content": {"Instagram広告 の秘密の本文"}})
	require.Equal(t, http.StatusOK, rec.Code)
	newest := lastID(t, a.get("/projects/"+id+"/messages", true).Body.String())

	var raw json.RawMessage
	require.NoError(t, wsjson.Read(ctx, conn, &raw))
	var event map[string]string
	require.NoError(t, json.Unmarshal(raw, &event))
	assert.Equal(t, map[string]string{"type": "message.created", "message_id": newest}, event, "only type and id; no content")
	assert.NotContains(t, string(raw), "秘密の本文")

	jobID, cardID := a.announceProgress(id, "生成中", domain.JobQueued)
	require.NoError(t, wsjson.Read(ctx, conn, &raw)) // message.created for the card
	require.NoError(t, repository.NewJobRepository(a.db).MarkRunning(ctx, jobID))
	a.svc.Chat.JobChanged(ctx, jobID)
	require.NoError(t, wsjson.Read(ctx, conn, &raw))
	require.NoError(t, json.Unmarshal(raw, &event))
	assert.Equal(t, map[string]string{"type": "card.updated", "message_id": cardID}, event)
}

func TestWebSocket_UnknownProjectAndForeignOriginAreRefused(t *testing.T) {
	a := newApp(t)
	id := a.createProject("動画")
	server := httptest.NewServer(a.engine)
	defer server.Close()
	base := "ws" + strings.TrimPrefix(server.URL, "http")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, resp, err := websocket.Dial(ctx, base+"/ws/projects/missing", nil)
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	_, resp, err = websocket.Dial(ctx, base+"/ws/projects/"+id, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example.com"}}})
	require.Error(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}
