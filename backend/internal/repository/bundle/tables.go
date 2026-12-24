package bundle

const (
	byProject = `project_id = :pid`
	byShot    = `shot_id IN (SELECT sh.id FROM shot sh JOIN scene sc ON sc.id = sh.scene_id WHERE sc.project_id = :pid)`
	byTake    = `take_id IN (SELECT t.id FROM take t JOIN prompt_version pv ON pv.id = t.prompt_version_id
		JOIN shot sh ON sh.id = pv.shot_id JOIN scene sc ON sc.id = sh.scene_id WHERE sc.project_id = :pid)`
)

// bundleTables is every table a bundle carries. A table that belongs to a Project MUST be listed
// here, or in unbundledTables with the reason (TestBundle_EveryTableIsBundledOrHasAReasonNotToBe enforces it).
var bundleTables = []bundleTable{
	{name: "project", where: `id = :pid`, detach: []string{"series_id", "episode_number", "inherited_series_version_id", "inherited_world_state_version_id"}},
	{name: "project_policy", where: byProject, noID: true},
	{name: "project_judge_feature", where: byProject, noID: true},
	{name: "brief", where: byProject},
	{name: "asset", where: byProject},
	{name: "chat_message", where: byProject},
	{name: "character", where: byProject, detach: []string{"origin_id"}},
	{name: "product", where: byProject, detach: []string{"origin_id"}},
	{name: "location", where: byProject, detach: []string{"origin_id"}},
	{name: "script_version", where: byProject},
	{name: "scene", where: byProject},
	{name: "shot", where: `scene_id IN (SELECT id FROM scene WHERE project_id = :pid)`},
	{name: "prompt_version", where: byShot},
	{name: "take", where: `prompt_version_id IN (SELECT pv.id FROM prompt_version pv JOIN shot sh ON sh.id = pv.shot_id
		JOIN scene sc ON sc.id = sh.scene_id WHERE sc.project_id = :pid)`},
	{name: "judge_result", where: byTake},
	{name: "repair_action", where: `judge_result_id IN (SELECT jr.id FROM judge_result jr WHERE jr.` + byTake + `)`},
	{name: "repair_shadow", where: `repair_action_id IN (SELECT ra.id FROM repair_action ra WHERE ra.judge_result_id IN
		(SELECT jr.id FROM judge_result jr WHERE jr.` + byTake + `))`},
	{name: "world_state_version", where: byProject},
	{name: "state_diff", where: byShot},
	{name: "edit_timeline_version", where: byProject},
	{name: "editor_judge_result", where: `edit_timeline_version_id IN (SELECT id FROM edit_timeline_version WHERE project_id = :pid)`},
	{name: "reshoot_request", where: byProject},
	{name: "audio_timeline_version", where: byProject},
	{name: "voice_clone", where: byProject},
	{name: "final_qc_result", where: byProject},
	{name: "export", where: byProject},
	{name: "lock", where: byProject},
	{name: "cost_ledger_entry", where: byProject},
	{name: "human_intervention", where: byProject},
	{name: "reference_item", where: byProject},
	{name: "branch", where: byProject},
	{name: "branch_version", where: `branch_id IN (SELECT id FROM branch WHERE project_id = :pid)`},
	{name: "brand_constraint", where: byProject},
	{name: "note", where: byProject, detach: []string{"origin_id"}},
	{name: "note_version", where: `note_id IN (SELECT id FROM note WHERE project_id = :pid)`},
	{name: "replan_proposal", where: byProject},
	{name: "note_promotion", where: `note_version_id IN (SELECT v.id FROM note_version v JOIN note n ON n.id = v.note_id WHERE n.project_id = :pid)`},
	{name: "review_request", where: byProject},
	{name: "review_response", where: `review_request_id IN (SELECT id FROM review_request WHERE project_id = :pid)`},
	{name: "review_comment", where: `review_response_id IN (SELECT s.id FROM review_response s JOIN review_request q ON q.id = s.review_request_id WHERE q.project_id = :pid)`},
}
