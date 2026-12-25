package reftag_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/reftag"
)

func TestParse_SplitsDeduplicatesAndChecksLimits(t *testing.T) {
	tags, err := reftag.Parse(" Hero,hero 主役、close-up　 \n night,,")
	require.NoError(t, err)
	assert.Equal(t, []string{"Hero", "主役", "close-up", "night"}, tags)

	tags, err = reftag.Parse("")
	require.NoError(t, err)
	assert.NotNil(t, tags)
	assert.Empty(t, tags)

	_, err = reftag.Parse(strings.Repeat("a", reftag.MaxRunes+1))
	assert.Error(t, err)
	_, err = reftag.Parse(strings.Repeat("あ", reftag.MaxRunes))
	assert.NoError(t, err, "the limit counts characters, not bytes")
	_, err = reftag.Parse("1 2 3 4 5 6 7 8 9 10 11")
	assert.Error(t, err)
	_, err = reftag.Parse("1 2 3 4 5 6 7 8 9 10")
	assert.NoError(t, err)
}
