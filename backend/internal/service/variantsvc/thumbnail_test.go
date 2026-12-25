package variantsvc_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/previewcache"
	"github.com/ousiassllc/mam/backend/internal/service/variantsvc"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

func TestSubmission_HoldsTheThumbnailOfTheVideo(t *testing.T) {
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	r := newRig(t, false)
	id := r.source()
	chosen := r.propose(id).Items[0]
	_, err = r.svc.Generate(r.ctx, id, []string{chosen.VariantID}, false)
	require.NoError(t, err)
	child := r.view(id).Items[0].ProjectID
	require.NoError(t, os.MkdirAll(filepath.Join(r.assets, child), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(r.assets, child, "out.mp4"), testenv.PatternVideo(t, "640x360", 1), 0o600))
	r.exec(`INSERT INTO export (id, project_id, file_path, resolution, aspect_ratio, codec) VALUES ('e1', ?, ?, '1080p', '16:9', 'h264')`, child, child+"/out.mp4")
	previews := previewcache.New(slog.New(slog.DiscardHandler), r.assets, 1<<30)
	defer previews.Close()
	svc := variantsvc.New(variantsvc.Deps{DB: r.db, AssetsDir: r.assets, Media: &tools, Previews: previews})

	z, err := svc.Submission(r.ctx, id)

	require.NoError(t, err)
	require.Len(t, z.Items, 1)
	assert.Equal(t, "A/thumbnail.jpg", z.Items[0].Thumbnail)
	path, err := svc.Thumbnail(r.ctx, id, chosen.VariantID)
	require.NoError(t, err)
	assert.FileExists(t, path)
}
