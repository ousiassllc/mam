package approvalack

import (
	"regexp"
	"strings"
)

// adoptBestTake matches a whole reply that asks for the best Take, so that a question, a refusal or a
// longer instruction is not read as the choice.
var adoptBestTake = regexp.MustCompile(`(?i)^(?:では|じゃあ|それでは)?[、,\s]*(?:そのまま\s*)?` +
	`(?:(?:最も|一番|いちばん)\s*(?:良い|よい|いい)\s*(?:take|テイク)|ベスト\s*(?:take|テイク)|ai\s*pick(?:\s*の\s*(?:take|テイク))?)` +
	`\s*(?:を|で)?[、\s]*(?:そのまま)?\s*` +
	`(?:採用(?:する|します|して(?:ください|下さい|ほしい|欲しい)?|でお願いします|をお願いします)?|お願いします|使(?:う|います|って(?:ください|下さい)?))$`)

// AsksBestTake reports whether the reply to a Repair Escalation asks to adopt the best Take.
func AsksBestTake(reply string) bool {
	return adoptBestTake.MatchString(strings.Trim(strings.TrimSpace(reply), "。.!！ "))
}
