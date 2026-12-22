package middleware_test

import (
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/router"
	"github.com/ousiassllc/mam/backend/internal/router/settingsroutes"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/chat"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/gentesttest"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
	"github.com/ousiassllc/mam/backend/internal/service/servicetest"
	workflowsvc "github.com/ousiassllc/mam/backend/internal/service/workflows"
	"github.com/ousiassllc/mam/backend/internal/testenv"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
)

// registeredRoutes are the routes ("POST /x/:id") of a router that has every service an upload route needs.
func registeredRoutes(t *testing.T) map[string]bool {
	t.Helper()
	rig := gentesttest.New(t)
	svc := servicetest.New(t, service.Deps{DB: rig.DB, Credentials: credentialtest.New()})
	settings := settingsroutes.New(t.TempDir()+"/llm.json", false, t.TempDir()+"/m.json", false)
	settings.Gentest = rig.Svc
	// Registration only stores these; no request is served here.
	settings.Workflows, settings.ModelManager, settings.GentestChat = &workflowsvc.Service{}, &modelmanager.Service{}, &chat.Service{}

	routes := map[string]bool{}
	for _, r := range router.New(svc, router.Options{Settings: settings}).Routes() {
		routes[r.Method+" "+r.Path] = true
	}
	return routes
}

func TestEveryUploadRouteIsARegisteredRoute(t *testing.T) {
	testenv.Parallel(t)
	routes := registeredRoutes(t)
	for route := range middleware.UploadRoutes {
		assert.Contains(t, routes, route, "uploadRoutes lists a route the router does not have")
	}
}

// multipartForms are the forms of the templates that post multipart/form-data: the key is "<file under web/> <verb> <the source of
// the URL>", the value the routes the URL can be. A new multipart form fails the test until it is listed here with its route, and
// the route has to be in uploadRoutes: else MaxBody refuses a body over 1 MiB with 413 (Issue #1237).
var multipartForms = map[string][]string{
	`organisms/chat_composer.templ post paths.Project(p.ID, "messages")`:                                        {"POST /projects/:id/messages"},
	`organisms/editorpanel/stages.templ post paths.Project(d.Project.ID, "audio", "voices")`:                    {"POST /projects/:id/audio/voices"},
	`organisms/gentest/chat/attach.templ post filesPath()`:                                                      {"POST /generation-test/chat/files"},
	`organisms/gentest/compose.templ post paths.GenerationTestPart("estimate")`:                                 {"POST /generation-test/estimate"},
	`organisms/gentest/faceswapbox/box.templ post paths.GenerationTestPart("results", f.ResultID, "face-swap")`: {"POST /generation-test/results/:id/face-swap"},
	`organisms/gentest/match.templ post paths.GenerationTestPart("match", "estimate")`:                          {"POST /generation-test/match/estimate"},
	`organisms/gentestinpaint/form.templ post paths.GenerationTestPart("inpaint", "estimate")`:                  {"POST /generation-test/inpaint/estimate"},
	`organisms/modelmgr/loraimport/lora.templ post InspectURL`:                                                  {"POST /model-manager/loras/inspect"},
	`organisms/new_project_form.templ post paths.Projects()`:                                                    {"POST /projects"},
	`organisms/projectimport/form.templ post paths.ProjectImport()`:                                             {"POST /projects/import"},
	`organisms/reference_library.templ post paths.Project(d.Project.ID, "references")`:                          {"POST /projects/:id/references"},
	`organisms/review_workspace.templ post paths.ReviewImport()`:                                                {"POST /reviews/import"},
	`organisms/reviewlist/list.templ post paths.Project(d.ProjectID, "reviews", "feedback")`:                    {"POST /projects/:id/reviews/feedback"},
	`organisms/voicereference/form.templ put d.URL`:                                                             {"PUT /series/:id/characters/:characterId/voice-reference", "PUT /projects/:id/characters/:characterId/voice-reference"},
	`organisms/voicetrainpanel/panel.templ post d.URL + "/clips"`:                                               {"POST /series/:id/characters/:characterId/voice-training/clips", "POST /projects/:id/characters/:characterId/voice-training/clips"},
	`organisms/workflows/panel.templ post paths.WorkflowsPart("import")`:                                        {"POST /workflows/import"},
}

var (
	multipartAttr = regexp.MustCompile(`(?:hx-encoding|enctype)"?\s*([=:])\s*\{?\s*"multipart/form-data"`)
	hxVerb        = regexp.MustCompile(`\shx-(post|put|patch)=(?:\{\s*(.+?)\s*\}|"([^"]*)")`)
)

// openTag is the start tag (with its attributes) of the <form> that holds src[at], "" when src[at] is in none.
func openTag(src string, at int) string {
	start := strings.LastIndex(src[:at], "<form")
	if start < 0 {
		return ""
	}
	depth, quoted := 0, false
	for i := start; i < len(src); i++ {
		switch c := src[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{':
			depth++
		case c == '}':
			depth--
		case c == '>' && depth == 0:
			if i < at {
				return ""
			}
			return src[start : i+1]
		}
	}
	return ""
}

func TestEveryMultipartFormOfTheTemplatesPostsToAnUploadRoute(t *testing.T) {
	testenv.Parallel(t)
	web := os.DirFS("..")
	found := map[string]bool{}
	require.NoError(t, fs.WalkDir(web, ".", func(path string, d fs.DirEntry, err error) error {
		source := strings.HasSuffix(path, ".templ") ||
			strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_templ.go") && !strings.HasSuffix(path, "_test.go")
		if err != nil || d.IsDir() || !source {
			return err
		}
		raw, err := fs.ReadFile(web, path)
		if err != nil {
			return err
		}
		src := string(raw)
		attrs := multipartAttr.FindAllStringSubmatchIndex(src, -1)
		if !strings.HasPrefix(path, "handler/") && !strings.HasPrefix(path, "middleware/") { // those read the header, they set no form
			assert.Len(t, attrs, strings.Count(src, `"multipart/form-data"`),
				"%s names multipart/form-data other than as the hx-encoding / enctype of an element: teach this test its route", path)
		}
		for _, m := range attrs {
			tag := openTag(src, m[0])
			verb := hxVerb.FindStringSubmatch(tag)
			if !assert.True(t, strings.HasSuffix(path, ".templ") && src[m[2]:m[3]] == "=" && verb != nil,
				"%s sets multipart/form-data outside a <form> with hx-post / hx-put: teach this test its route", path) {
				continue
			}
			found[path+" "+verb[1]+" "+verb[2]+verb[3]] = true
		}
		return nil
	}))

	assert.ElementsMatch(t, slices.Collect(maps.Keys(multipartForms)), slices.Collect(maps.Keys(found)),
		"the multipart forms of the templates and multipartForms differ")
	routes := registeredRoutes(t)
	for form, targets := range multipartForms {
		for _, route := range targets {
			assert.Contains(t, middleware.UploadRoutes, route, "%s: the route of a multipart form is not in uploadRoutes", form)
			assert.Contains(t, routes, route, "%s: no such route", form)
		}
	}
}
