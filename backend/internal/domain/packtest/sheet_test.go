// Package packtest tests the Reference Pack of domain (the directory of domain itself is at its line limit).
package packtest

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// A video model keeps the first references when it takes fewer, so the order says which sheet stays.
func TestReferences_TheShapeSheetStaysBeforeTheDetailSheetAndBothBeforeTheSetting(t *testing.T) {
	shot := domain.Shot{ShotSpec: []byte(`{"references":[
		{"kind":"location","asset_id":"room"},
		{"kind":"product","sheet":"detail","asset_id":"logo"},
		{"kind":"character","asset_id":"face"},
		{"kind":"product","asset_id":"shape"}]}`)}

	var got []string
	for _, r := range shot.References() {
		got = append(got, r.AssetID)
	}

	assert.Equal(t, []string{"face", "shape", "logo", "room"}, got)
}

func TestSameReference_TheTwoSheetsOfAProductDoNotReplaceEachOther(t *testing.T) {
	shape := domain.Reference{Kind: domain.RefProduct, Name: "Serum"}
	detail := domain.Reference{Kind: domain.RefProduct, Name: "Serum", Sheet: domain.SheetDetail}

	assert.False(t, domain.SameReference(shape, detail))
	// Taken from the Library under the name the detail sheet was saved with, it is the detail sheet again.
	pinned := domain.ReferenceItem{Kind: domain.RefProduct, Name: detail.LibraryName()}.Reference()
	assert.True(t, domain.SameReference(pinned, detail))
	assert.False(t, domain.SameReference(pinned, shape))

	long := domain.Reference{Kind: domain.RefProduct, Name: strings.Repeat("あ", domain.MaxReferenceNameRunes), Sheet: domain.SheetDetail}
	assert.Equal(t, domain.SheetDetail, domain.ReferenceItem{Kind: domain.RefProduct, Name: long.LibraryName()}.Reference().Sheet)
	assert.Len(t, []rune(long.LibraryName()), domain.MaxReferenceNameRunes)
}
