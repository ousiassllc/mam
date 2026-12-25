// Package directorreply is the fixed replies of a direction typed into the chat that was not carried out (spec/spec.md §24).
// It is a package of its own because service is at its size limit.
package directorreply

import "strings"

// AskWhichShot answers a direction about a Shot that does not say which one.
const AskWhichShot = "どの Shot への指示ですか？ Take カードに返信するか、「Scene 1 の Shot 2」のように指定してください。"

// unsupportedFixed is the reply to Example 4 (spec/spec.md): a timeline edit or an extra Shot asked
// for in chat. The model's own reason is not used for those.
const unsupportedFixed = "その操作にはまだ対応していません"

// Unsupported is what the thread shows for an unsupported direction. A request to change the
// Edit Timeline or to add a Shot always gets unsupportedFixed, even when the interpreter wrote
// another sentence. Other unsupported directions keep that sentence, or the fixed one when it is empty.
func Unsupported(message, reason string) string {
	if isTimelineOrExtraShot(message) || strings.TrimSpace(reason) == "" {
		return unsupportedFixed
	}
	return strings.TrimSpace(reason)
}

// isTimelineOrExtraShot reports whether the director asked to change a clip's length (Example 4) or
// to add a Shot. Chat does not do either.
func isTimelineOrExtraShot(message string) bool {
	m := strings.ToLower(message)
	if strings.Contains(m, "タイムライン") || strings.Contains(m, "timeline") || strings.Contains(m, "尺") {
		return true
	}
	if strings.Contains(m, "秒") && (strings.Contains(m, "長") || strings.Contains(m, "短")) {
		return true
	}
	aboutShot := strings.Contains(m, "ショット") || strings.Contains(m, "shot") || strings.Contains(m, "カット")
	asksMore := strings.Contains(m, "追加") || strings.Contains(m, "足して") || strings.Contains(m, "増や")
	return aboutShot && asksMore
}
