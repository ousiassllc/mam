package localhttp_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localhttp"
	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
)

// downloader is a client of a server that answers /view with handler, under an unresponsive limit of 300 ms.
func downloader(t *testing.T, handler http.HandlerFunc) (*localhttp.Client, string) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := localhttp.New("box", localcfg.Endpoint{Kind: localcfg.KindComfyUI, BaseURL: srv.URL}, credentialtest.New(), t.TempDir())
	require.NoError(t, err)
	c.PollEvery, c.Unresponsive = 10*time.Millisecond, 300*time.Millisecond
	return c, srv.URL + "/view"
}

func TestADownloadWhoseBodyStopsArrivingIsGivenUp(t *testing.T) {
	for _, stage := range []bool{false, true} {
		c, url := downloader(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("part"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		})
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()

		_, _, err := c.Download(ctx, url, stage, 1<<20)

		var silent *localcfg.UnresponsiveError
		require.ErrorAs(t, err, &silent)
		require.NoError(t, ctx.Err())
	}
}

// The limit is on the silence, not on the whole download. The pauses are the slow server under test.
func TestADownloadThatKeepsArrivingMayTakeLongerThanTheLimit(t *testing.T) {
	c, url := downloader(t, func(w http.ResponseWriter, _ *http.Request) {
		for range 6 {
			_, _ = io.WriteString(w, "part")
			w.(http.Flusher).Flush()
			time.Sleep(100 * time.Millisecond)
		}
	})

	blob, _, err := c.Download(t.Context(), url, false, 1<<20)

	require.NoError(t, err)
	data, err := blob.Bytes()
	require.NoError(t, err)
	assert.Len(t, data, 24)
}

// A transfer cut at the same place every time is not progress, however often a part of it arrives again.
func TestADownloadThatIsAlwaysCutAtTheSamePlaceIsGivenUp(t *testing.T) {
	c, url := downloader(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "part")
	})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, _, err := c.Download(ctx, url, false, 1<<20)

	var silent *localcfg.UnresponsiveError
	require.ErrorAs(t, err, &silent)
	require.NoError(t, ctx.Err())
}
