package artdirector

import (
	"context"
	"errors"
	"net/http"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
)

type answer struct {
	References []Plan `json:"references"`
}

const photoRules = `

Supplied photos: the images attached to this request are the client's own material, numbered "Supplied photo N". Look at them and tell what each shows (the front of the product, a scene of use, a logo, a person, a place); use the role in a caption when it has one.
- For a reference whose subject a photo shows, set "use_uploaded": true and "source_image": N (the photo that shows it best; for a product the one of the front of the package), and write the prompt from what you see (shape, proportions, material, colours, label). Never describe another shape.`

const strictRule = `
- The product photo you name in "source_image" is used unchanged as the shape sheet of the product, so the keyframe prompt must show exactly that package.
- The photo is never redrawn into a detail sheet. Set "source_image" on the "detail" sheet only when another supplied photo shows the logo or the text close up; that photo is used unchanged.`

const arrangeRule = `
- Both product sheets are generated anew from the photos: keep the shape, label and logo of the product; background, light and composition may be arranged.`

const unseenNote = "\n(The photos cannot be shown to you. Set \"use_uploaded\" true where they are likely the material and leave \"source_image\" out.)\n"

// ask calls the model with the supplied photos. A model that cannot take images refuses the request; it is then asked without them.
func (d *Director) ask(ctx context.Context, in Input) (answer, error) {
	req := llm.Request{System: system, User: userPrompt(in), Images: in.Photos}
	if len(in.Photos) > 0 {
		rule := strictRule
		if in.Arrange {
			rule = arrangeRule
		}
		req.System += photoRules + rule
	}
	ans, err := llm.CompleteJSON[answer](ctx, d.llm, llm.AgentArtDirector, req)
	var api *llm.APIError
	if len(req.Images) > 0 && errors.As(err, &api) &&
		(api.Status == http.StatusBadRequest || api.Status == http.StatusRequestEntityTooLarge || api.Status == http.StatusUnprocessableEntity) {
		req.Images, req.User = nil, req.User+unseenNote
		ans, err = llm.CompleteJSON[answer](ctx, d.llm, llm.AgentArtDirector, req)
	}
	return ans, err
}
