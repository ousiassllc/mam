// Package refclassify sorts the supplied images into front view / lifestyle scene / logo with the decision model of
// the role asset_classifier, and tells the set of a Reference Pack: the Art Director reads the class in the caption
// of each photo, and the front view comes first, so it is the Product Reference when none is named.
package refclassify

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"sync"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refgate"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/agent/imagematch"
)

// Classes of a supplied image.
const (
	Front     = "front"
	Lifestyle = "lifestyle"
	Logo      = "logo"
	Other     = "other"
)

var criteria = map[string]string{
	Front:     "A front view of the product or package on a plain background",
	Lifestyle: "A scene from life: the product used or placed in an environment, or people",
	Logo:      "A logo or brand mark on its own",
	Other:     "Anything else: another angle, a sketch, a detail",
}

var captions = map[string]string{Front: "front view of the product", Lifestyle: "lifestyle scene", Logo: "logo"}

var order = map[string]int{Front: 0, "": 1, Other: 1, Lifestyle: 2, Logo: 3}

const minConfidence = 0.6

// Classifier classifies each image once: assets never change. The zero value is ready.
type Classifier struct{ known sync.Map } // asset ID -> class

// Apply classifies the photos of set, names their class in Role and puts the front views first. Without a model,
// or when the call fails, the set stays as it is.
func (c *Classifier) Apply(ctx context.Context, d refgate.Decider, logger *slog.Logger, scope decision.Scope, set *refslot.Set) {
	if d == nil || len(set.Photos) == 0 || !d.Configured(decision.RoleAssetClassifier) {
		return
	}
	req := decision.Request{Scope: scope, Questions: map[string]decision.Question{}}
	var asked []string
	for _, p := range set.Photos {
		if _, ok := c.known.Load(p.AssetID); ok {
			continue
		}
		asked = append(asked, p.AssetID)
		mime, data := imagematch.Fit(p.Input.MimeType, p.Input.Data)
		req.Images = append(req.Images, decision.Image{MimeType: mime, Data: data})
		n := strconv.Itoa(len(asked))
		req.Questions["image_"+n] = decision.Question{Type: decision.TypeChoice, Instructions: "What is image number " + n + " (counting from 1)?", Criteria: criteria}
	}
	if len(asked) > 0 {
		res, err := d.Decide(ctx, decision.RoleAssetClassifier, req)
		if err != nil {
			if !errors.Is(err, decision.ErrNotConfigured) {
				logger.Warn("supplied images not classified", "shot_id", scope.ShotID, "err", err)
			}
			return
		}
		for i, id := range asked {
			a := res.Answers["image_"+strconv.Itoa(i+1)]
			if a.Confidence < minConfidence {
				a.Choice = Other
			}
			c.known.Store(id, a.Choice)
		}
	}
	class := func(p refslot.Photo) string {
		v, _ := c.known.Load(p.AssetID)
		s, _ := v.(string)
		return s
	}
	photos := slices.Clone(set.Photos)
	slices.SortStableFunc(photos, func(a, b refslot.Photo) int { return order[class(a)] - order[class(b)] })
	for i := range photos {
		if caption := captions[class(photos[i])]; caption != "" {
			if photos[i].Role != "" {
				caption += ", " + photos[i].Role
			}
			photos[i].Role = caption
		}
	}
	set.Photos = photos
}
