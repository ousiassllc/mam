// Package lockdims maps the LOCKs that apply to a Shot to the dimensions of the AI Video Judge that check them.
package lockdims

import "github.com/ousiassllc/mam/backend/internal/domain"

// dimensionsOfLock maps the LOCKed attributes of a Character, Product or Location to the Judge
// dimensions that check them (spec/spec.md §9.3): a deviation in such a dimension is a LOCK
// violation and fails the Take whatever the score.
var dimensionsOfLock = map[domain.WorldTarget]map[string][]domain.JudgeDimension{
	domain.TargetCharacter: {
		domain.LockParamIdentity: {domain.DimCharacterIdentity, domain.DimFace},
		"wardrobe":               {domain.DimCharacterConsistency},
		"hairstyle":              {domain.DimCharacterConsistency},
	},
	domain.TargetProduct: {
		domain.LockParamGeometry: {domain.DimProductGeometry},
		domain.LockParamLabel:    {domain.DimLogoTextAccuracy},
		"orientation":            {domain.DimProductAccuracy},
		"material":               {domain.DimProductAccuracy},
		"condition":              {domain.DimProductAccuracy},
	},
	domain.TargetLocation: {
		"time":                          {domain.DimLighting},
		"lighting_state":                {domain.DimLighting},
		"weather":                       {domain.DimBackground},
		domain.LockFieldLayoutReference: {domain.DimBackground},
	},
}

// dimensionsOfShotLock maps the parameters the user LOCKed on the Shot itself (PUT /shots/:id/locks,
// spec/spec.md §6) to the Judge dimensions that check them.
var dimensionsOfShotLock = map[domain.LockParameter][]domain.JudgeDimension{
	domain.ParamCharacterIdentity: {domain.DimCharacterIdentity, domain.DimFace},
	domain.ParamProductGeometry:   {domain.DimProductGeometry},
	domain.ParamActing:            {domain.DimActing},
	domain.ParamCamera:            {domain.DimCameraMotion},
	domain.ParamLighting:          {domain.DimLighting},
}

// Of maps the LOCKs that apply to the Shot to Judge dimensions. The Character,
// Product and Location of the Shot are found in the World State by ID or name (the Shot Spec
// uses either); an attribute is LOCKed by a lock row of that entity, and Character Identity and
// Product Geometry also by the Shot Spec itself ("locked"). The parameters LOCKed on the Shot
// (shotLocks: Character Identity, Product Geometry, Acting, Camera, Lighting) count as well.
func Of(spec domain.ShotSpec, world domain.WorldContext, locks domain.LockSet, shotLocks domain.ParameterLocks) map[domain.JudgeDimension]bool {
	out := map[domain.JudgeDimension]bool{}
	for param, dims := range dimensionsOfShotLock {
		if shotLocks.Locked(param) {
			for _, d := range dims {
				out[d] = true
			}
		}
	}
	mark := func(target domain.WorldTarget, id string) {
		for field, dims := range dimensionsOfLock[target] {
			if locks.Locked(target, id, field) {
				for _, d := range dims {
					out[d] = true
				}
			}
		}
	}
	if c := spec.Character; c != nil {
		id := c.ID
		if w, ok := world.Character(c.ID); ok {
			id = w.ID
		}
		mark(domain.TargetCharacter, id)
		if c.Identity == "locked" {
			out[domain.DimCharacterIdentity], out[domain.DimFace] = true, true
		}
	}
	if p := spec.Product; p != nil {
		id := p.ID
		if w, ok := world.Product(p.ID); ok {
			id = w.ID
		}
		mark(domain.TargetProduct, id)
		if p.Geometry == "locked" {
			out[domain.DimProductGeometry] = true
		}
	}
	if l := spec.Location; l != nil {
		id := l.ID
		if w, ok := world.Location(l.ID); ok {
			id = w.ID
		}
		mark(domain.TargetLocation, id)
	}
	return out
}
