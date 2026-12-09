package tasks

import "strings"

// TShirtToPoints maps standard T-Shirt sizes to integer story points.
var TShirtToPoints = map[string]int{
	"XS": 1,
	"S":  2,
	"M":  3,
	"L":  5,
	"XL": 8,
}

// ParseStoryPointInput normalizes either numeric points or T-Shirt label ("XS".."XL").
func ParseStoryPointInput(raw string) (int, bool) {
	upper := strings.ToUpper(strings.TrimSpace(raw))
	if pts, ok := TShirtToPoints[upper]; ok {
		return pts, true
	}
	return 0, false
}

// ColumnSummary represents Kanban column count and total story points.
type ColumnSummary struct {
	StatusID    string `json:"status_id"`
	TaskCount   int    `json:"task_count"`
	TotalPoints int    `json:"total_points"`
}

// ComputeColumnRollup computes task count and story point sum per status_id.
func ComputeColumnRollup(taskList []Task) map[string]ColumnSummary {
	rollup := make(map[string]ColumnSummary)
	// First compute subtask sums per parent_task_id
	subtaskSums := make(map[string]int)
	for _, t := range taskList {
		if t.ParentTaskID != nil && t.StoryPoints != nil {
			subtaskSums[t.ParentTaskID.String()] += *t.StoryPoints
		}
	}
	for _, t := range taskList {
		sid := t.StatusID.String()
		sum := rollup[sid]
		sum.StatusID = sid
		sum.TaskCount++
		if t.ParentTaskID == nil {
			if t.StoryPoints != nil {
				sum.TotalPoints += *t.StoryPoints
			} else {
				sum.TotalPoints += subtaskSums[t.ID.String()]
			}
		}
		rollup[sid] = sum
	}
	return rollup
}
