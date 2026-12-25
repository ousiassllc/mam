package graphfile_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/graphfile"
	"github.com/ousiassllc/mam/backend/internal/media/picture"
)

// A cut of many clips with a Motion each must still fit the command line of Windows (32,767 characters in all).
func TestRender_TheCommandLineStaysShortHoweverManyClipsMove(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake ffmpeg is a shell script")
	}
	dir := t.TempDir()
	script := func(name, body string) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700)) // #nosec G306 -- a test's fake executable
		return path
	}
	sizes, take := filepath.Join(dir, "sizes"), filepath.Join(dir, "take.mp4")
	// The fake ffmpeg notes the length of its arguments and writes the last one, its output.
	ffmpeg := script("ffmpeg", `printf '%s' "$*" | wc -c >> `+sizes+"\nfor out; do :; done\n: > \"$out\"\n")
	ffprobe := script("ffprobe", `echo '{"format":{"duration":"4"},"streams":[{"codec_type":"video","width":720,"height":1280,"r_frame_rate":"24/1"}]}'`+"\n")
	cuts := make([]media.Cut, 100)
	for i := range cuts {
		cuts[i] = media.Cut{Path: take, End: 2, Motion: picture.Motion{Kind: picture.PushIn, Amount: 0.1}}
	}

	_, err := media.At(ffmpeg, ffprobe).Render(context.Background(), cuts, media.RenderOptions{}, filepath.Join(dir, "out.mp4"))

	require.NoError(t, err)
	got, err := os.ReadFile(sizes)
	require.NoError(t, err)
	n, err := strconv.Atoi(strings.TrimSpace(string(got)))
	require.NoError(t, err)
	assert.Less(t, n, 32767)
}

func TestRun_AnOlderFfmpegReadsTheGraphWithFilterComplexScript(t *testing.T) {
	var options []string
	run := func(args []string) error {
		require.Len(t, args, 4)
		graph, err := os.ReadFile(args[2])
		require.NoError(t, err)
		assert.Equal(t, "[0:v]null[v]", string(graph))
		assert.Equal(t, []string{"-y", "out"}, []string{args[0], args[3]})
		options = append(options, args[1])
		if args[1] == "-/filter_complex" {
			return errors.New("ffmpeg: exit status 1: Unrecognized option '/filter_complex'")
		}
		return nil
	}

	require.NoError(t, graphfile.Run(t.TempDir(), "[0:v]null[v]", []string{"-y"}, []string{"out"}, run))

	assert.Equal(t, []string{"-/filter_complex", "-filter_complex_script"}, options)
}

func TestRun_AnotherFailureIsNotRunAgain(t *testing.T) {
	calls, failure := 0, errors.New("ffmpeg: exit status 1: No such filter: 'nope'")

	err := graphfile.Run(t.TempDir(), "nope[v]", nil, nil, func([]string) error { calls++; return failure })

	assert.ErrorIs(t, err, failure)
	assert.Equal(t, 1, calls)
}
