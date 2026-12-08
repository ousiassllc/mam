package oauth_test

import (
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/chatgpt/oauth"
)

// tokenOf returns the value of name (--bone, --ink) in the block of tokens.css that opens with opener.
func tokenOf(t *testing.T, opener, name string) string {
	t.Helper()
	raw, err := os.ReadFile("../../../../static/src/css/tokens.css")
	require.NoError(t, err)
	dark, err := os.ReadFile("../../../../static/src/css/tokens-dark.css")
	require.NoError(t, err)
	css := string(raw) + string(dark)
	start := strings.Index(css, opener)
	require.GreaterOrEqual(t, start, 0, "tokens.css has %q", opener)
	block := css[start:]
	block = block[:strings.Index(block, "}")]
	m := regexp.MustCompile(name + `:\s*(#[0-9a-fA-F]{6});`).FindStringSubmatch(block)
	require.NotNil(t, m, "%q has %s", opener, name)
	return strings.ToLower(m[1])
}

func bodyOf(t *testing.T, url string) (int, string) {
	t.Helper()
	res := get(t, url)
	b, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res.StatusCode, string(b)
}

// The page the browser lands on after the sign-in takes the dark colours of tokens.css under a dark OS only; under a light OS
// it stays the browser default, so Light does not change (C5, #1263).
func TestCallback_PagesFollowTheDarkSystemWithTheTokensOfTheDarkTheme(t *testing.T) {
	bone := tokenOf(t, `:root[data-theme="dark"] {`, "--bone")
	ink := tokenOf(t, `:root[data-theme="dark"] {`, "--ink")

	listen := func(state string) (string, func()) {
		cb, err := oauth.Listen([]int{0}, state)
		require.NoError(t, err)
		return "http://127.0.0.1:" + strconv.Itoa(cb.Port()) + "/auth/callback", cb.Close
	}
	same, closeSame := listen("right")
	defer closeSame()
	denied, closeDenied := listen("right")
	defer closeDenied()

	// In order: the first request with the right state ends the attempt, so the next one finds it over.
	for _, c := range []struct {
		name   string
		url    string
		status int
	}{
		{"wrong state", same + "?code=evil&state=wrong", http.StatusBadRequest},
		{"signed in", same + "?code=abc&state=right", http.StatusOK},
		{"already ended", same + "?code=again&state=right", http.StatusConflict},
		{"refused", denied + "?error=access_denied&state=right", http.StatusOK},
	} {
		status, body := bodyOf(t, c.url)
		assert.Equal(t, c.status, status, c.name)
		assert.Contains(t, body, `<meta name="color-scheme" content="light dark">`, c.name)
		assert.Contains(t, body, "@media (prefers-color-scheme:dark){body{background:"+bone+";color:"+ink+"}}", c.name)
		assert.Equal(t, 1, strings.Count(body, "background:"), "%s: the dark media query is the only place with a colour", c.name)
	}
}
