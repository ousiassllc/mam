package graphfile_test

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/media/graphfile"
)

func TestImageSource_ReadsAnImageAndLeavesAPatternPathToTheDefaultReader(t *testing.T) {
	assert.Equal(t, "movie=filename='/tmp/a.png':f=image2:dec_threads=1", graphfile.ImageSource("/tmp/a.png"))
	assert.Equal(t, "movie=filename='/tmp/100%/a.png':dec_threads=1", graphfile.ImageSource("/tmp/100%/a.png"))
}

// An older ffmpeg refuses both the option that reads the graph from a file and dec_threads: each is dropped in turn.
func TestRun_DropsWhatAnOlderFFmpegDoesNotKnow(t *testing.T) {
	graph := graphfile.ImageSource("/tmp/a.png") + "[v]"
	var seen []string

	err := graphfile.Run(t.TempDir(), graph, nil, nil, func(args []string) error {
		b, err := os.ReadFile(args[1])
		require.NoError(t, err)
		seen = append(seen, args[0]+" "+string(b))
		switch len(seen) {
		case 1:
			return errors.New("Unrecognized option '/filter_complex'")
		case 2:
			return errors.New("[Parsed_movie_0] Option 'dec_threads' not found")
		}
		return nil
	})

	require.NoError(t, err)
	require.Len(t, seen, 3)
	assert.Equal(t, "-filter_complex_script movie=filename='/tmp/a.png':f=image2[v]", seen[2])
}
