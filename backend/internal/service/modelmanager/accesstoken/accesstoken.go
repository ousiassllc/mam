// Package accesstoken is a token of the model manager's downloads (Hugging Face, Civitai) in the key store: it is saved, replaced and
// removed, and apart from the requests that carry it only whether there is one and its last characters are told. It is a package of
// its own because package modelmanager is at its size limit.
package accesstoken

import (
	"errors"

	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/service/modelsettings"
)

// Token is the token of the credential provider Provider in Keys.
type Token struct {
	Keys     credential.Store
	Provider string
}

// Value is the token for a request ("" when none is stored).
func (t Token) Value() string {
	v, err := t.Keys.Get(t.Provider)
	if err != nil {
		return ""
	}
	return v
}

// Has says whether a token is stored, without reading it or its hint (the model list asks on every render).
func (t Token) Has() (bool, error) { return t.Keys.Has(t.Provider) }

// Status says whether a token is stored and its last characters; it never returns the token.
func (t Token) Status() (configured bool, lastChars string, err error) {
	ok, err := t.Keys.Has(t.Provider)
	if err != nil || !ok {
		return false, "", err
	}
	hint, err := credential.Hint(t.Keys, t.Provider)
	if err != nil {
		return false, "", err
	}
	return true, hint, nil
}

// Set stores the token, replacing the one there is. Empty or malformed is *modelsettings.InvalidError.
func (t Token) Set(raw string) error {
	token, problem := credential.CleanAPIKey(raw)
	if problem != "" {
		return &modelsettings.InvalidError{Message: problem}
	}
	if err := t.Keys.Set(t.Provider, token); errors.Is(err, credential.ErrTooLarge) {
		return &modelsettings.InvalidError{Message: "トークンが長すぎます"}
	} else if err != nil {
		return err
	}
	return nil
}

// Clear removes the token; removing a missing one is not an error.
func (t Token) Clear() error {
	if err := t.Keys.Delete(t.Provider); err != nil && !errors.Is(err, credential.ErrNotFound) {
		return err
	}
	return nil
}
