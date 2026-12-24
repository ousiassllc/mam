package providerbackends_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/liveness"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/viaprovider"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// replicateRun makes one Take through a fake Replicate whose status answers come from status, with a vendor timeout of 1 s.
func replicateRun(t *testing.T, status func(w http.ResponseWriter, host string, elapsed time.Duration)) error {
	t.Helper()
	var submitted atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			submitted.Store(time.Now().UnixNano())
			_, _ = w.Write([]byte(`{"id":"r1"}`))
		case r.URL.Path == "/predictions/r1":
			status(w, r.Host, time.Since(time.Unix(0, submitted.Load())))
		default:
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte(videoBytes))
		}
	}))
	t.Cleanup(srv.Close)
	cfg, b := backends(t, srv, viaprovider.Replicate, map[string]string{viaprovider.Replicate.Vendor(): "dummy-key"})
	vc := cfg.Vendors[modeladapter.VendorReplicate]
	vc.TimeoutSeconds = 1
	cfg.Vendors[modeladapter.VendorReplicate] = vc
	a := modeladapter.New(cfg, b)
	target := modeladapter.VideoTarget{Model: domain.ModelKling3, Resolution: "720p"}
	out, err := a.GenerateVideo(context.Background(), target, target, modeladapter.VideoJob{Spec: domain.ShotSpec{ShotObjective: "x"}, DurationSeconds: 5})
	if err == nil {
		out.File.Discard()
	}
	return err
}

func TestACloudJobThatKeepsAnsweringProcessingIsNotCutOffAtTheVendorTimeout(t *testing.T) {
	err := replicateRun(t, func(w http.ResponseWriter, host string, elapsed time.Duration) {
		if elapsed < 1500*time.Millisecond {
			_, _ = w.Write([]byte(`{"id":"r1","status":"processing"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"r1","status":"succeeded","output":"http://` + host + `/files/out.mp4"}`))
	})
	require.NoError(t, err)
}

func TestACloudJobWhoseStatusCannotBeReadIsCutOffAsUnresponsive(t *testing.T) {
	err := replicateRun(t, func(w http.ResponseWriter, _ string, _ time.Duration) { w.WriteHeader(http.StatusServiceUnavailable) })

	require.ErrorIs(t, err, modeladapter.ErrTimeout)
	require.ErrorIs(t, err, modeladapter.ErrAfterSubmit)
	var quiet *liveness.SilentError
	require.ErrorAs(t, err, &quiet)
	assert.Equal(t, time.Second, quiet.After)
}
