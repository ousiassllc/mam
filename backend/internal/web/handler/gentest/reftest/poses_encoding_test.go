package reftest_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"

	"github.com/ousiassllc/mam/backend/internal/web/paths"
)

func attrOf(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func findNode(n *html.Node, match func(*html.Node) bool) *html.Node {
	if n.Type == html.ElementNode && match(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findNode(c, match); found != nil {
			return found
		}
	}
	return nil
}

// inheritedEncoding is the hx-encoding htmx uses for a request of n: its own, else the nearest ancestor's.
func inheritedEncoding(n *html.Node) string {
	for ; n != nil; n = n.Parent {
		if v, ok := attrOf(n, "hx-encoding"); ok {
			return v
		}
	}
	return ""
}

// Issue #1284: the pose dialog sits inside the compose form, which is multipart. htmx adds the closest form to a POST and inherits its
// encoding, so a button of the dialog would send the attached input images, and MaxBody refuses more than 1 MiB with 413 on these routes.
// The buttons that install and delete the pose library (both series) must post urlencoded.
func TestThePoseLibraryButtonsDoNotInheritTheMultipartEncodingOfTheComposeForm(t *testing.T) {
	cases := []struct {
		route     string
		installed bool // the general library is installed before the dialog is opened
		adult     bool // the suggestive series is installed before the dialog is opened
	}{
		{route: paths.GenerationTestPoses("install")},
		{route: paths.GenerationTestPoses("remove"), installed: true},
		{route: paths.GenerationTestPoses("install-adult"), installed: true},
		{route: paths.GenerationTestPoses("remove-adult"), installed: true, adult: true},
	}
	for _, tc := range cases {
		t.Run(tc.route, func(t *testing.T) {
			s, lib := posesScreen(t, tc.installed)
			lib.Open.Store(true)
			if tc.adult {
				lib.InstallAdult(t)
			}
			page, err := html.Parse(strings.NewReader(s.page(paths.GenerationTest())))
			require.NoError(t, err)
			body := findNode(page, func(n *html.Node) bool { id, _ := attrOf(n, "id"); return id == "gt-pose-body" })
			require.NotNil(t, body, "the page holds the pose dialog")

			// What htmx does with the answer of the dialog's opening: its nodes become the body's children.
			nodes, err := html.ParseFragment(strings.NewReader(s.get(paths.GenerationTestPoses()).Body.String()), body)
			require.NoError(t, err)
			for c := body.FirstChild; c != nil; c = body.FirstChild {
				body.RemoveChild(c)
			}
			for _, n := range nodes {
				body.AppendChild(n)
			}

			button := findNode(body, func(n *html.Node) bool { v, _ := attrOf(n, "hx-post"); return v == tc.route })
			require.NotNil(t, button, "the dialog has the button of %s", tc.route)
			form := button.Parent
			for form != nil && form.Data != "form" {
				form = form.Parent
			}
			require.NotNil(t, form, "the button sits in the compose form")
			assert.Equal(t, "multipart/form-data", inheritedEncoding(form))
			assert.Equal(t, "application/x-www-form-urlencoded", inheritedEncoding(button))
		})
	}
}
