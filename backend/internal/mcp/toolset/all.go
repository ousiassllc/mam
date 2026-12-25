// Package toolset is the list of the tool packages the MCP server serves. Adding a tool package is one
// line in Register, nothing else in shared code (see ../README.md).
package toolset

import (
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/analytics"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/brand"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/chat"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/chatgptauth"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/credentials"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/decisionmodels"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/director"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/editor"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/editorstage"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/files"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/gentest"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/gentestface"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/gentestposes"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/gentestrecipe"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/gentestvideo"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/health"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/jobs"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/localmodels"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/logs"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/modelmgr"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/modelmgr/civitaitools"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/modelmgr/loratools"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/policy"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/projectbundle"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/projectcore"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/projects"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/promotion"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/review"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/runtimemodels"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/serverinfo"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/settings"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/shotaudio"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/shotgen"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/shotplan"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/takes"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/variants"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/videoprovider"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/workflows"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/worldnotes"
	"github.com/ousiassllc/mam/backend/internal/service"
)

// Register adds every tool package to r.
func Register(r *mcpkit.Registrar, svc *service.Services) {
	serverinfo.Register(r, svc)
	jobs.Register(r, svc)
	logs.Register(r, svc)
	credentials.Register(r, svc)
	files.Register(r, svc)
	projects.Register(r, svc)

	projectcore.Register(r, svc)
	chat.Register(r, svc)
	projectbundle.Register(r, svc)

	shotplan.Register(r, svc)
	director.Register(r, svc)
	shotgen.Register(r, svc)
	shotaudio.Register(r, svc)
	takes.Register(r, svc)
	promotion.Register(r, svc) // draft generation and the promotion of a draft Take (#1305)
	variants.Register(r, svc)

	worldnotes.Register(r, svc)

	policy.Register(r, svc)
	brand.Register(r, svc)
	analytics.Register(r, svc)
	health.Register(r, svc)
	settings.Register(r, svc)
	decisionmodels.Register(r, svc) // the decision model of each role (#1309); below settings' size limit
	videoprovider.Register(r, svc)  // the API provider of the cloud video models (#1136): the package is below settings, which is at its size limit
	localmodels.Register(r, svc)
	modelmgr.Register(r, svc)
	loratools.Register(r, svc)    // LoRA を追加 (#1119): the package is below modelmgr, which is at its size limit
	civitaitools.Register(r, svc) // the Civitai token (#1282): below modelmgr for the same reason
	runtimemodels.Register(r, svc)
	gentest.Register(r, svc)
	gentestface.Register(r, svc)
	gentestvideo.Register(r, svc)
	gentestrecipe.Register(r, svc)
	gentestposes.Register(r, svc)
	chatgptauth.Register(r, svc)
	workflows.Register(r, svc)

	editor.Register(r, svc)
	editorstage.Register(r, svc)
	review.Register(r, svc)
}
