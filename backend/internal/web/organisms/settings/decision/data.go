// Package decision is the "判断モデル" section of the settings screen: the provider and model of each role.
package decision

// Choice is one option of a provider pull-down.
type Choice struct{ Value, Label string }

// Target is the provider and model typed or saved for one slot; both "" is "none".
type Target struct{ Provider, Model string }

// Row is one role. Name is its ID in the form fields.
type Row struct {
	Name, Label, Note string
	Primary, Fallback Target
}

// Data is what the section shows.
type Data struct {
	Rows                   []Row
	Providers              []Choice
	Suggestions            []string
	CloudflareAccountID    string
	LocalBaseURL           string
	Error, Notice, Problem string
}
