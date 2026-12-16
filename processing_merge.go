package custd

import (
	"strconv"
	"strings"
)

// ProcessingMergeStrategy controls how conflicts are resolved when both user
// edits and a new extraction result modify the same line.
type ProcessingMergeStrategy string

const (
	// ProcessingMergeKeepUserEdits keeps the user's edited line on conflict.
	ProcessingMergeKeepUserEdits ProcessingMergeStrategy = "KEEP_USER_EDITS"
	// ProcessingMergePreferNewResult prefers the newly extracted line on conflict.
	ProcessingMergePreferNewResult ProcessingMergeStrategy = "PREFER_NEW_RESULT"
	// ProcessingMergeManual inserts Git-style conflict markers on conflict.
	ProcessingMergeManual ProcessingMergeStrategy = "MANUAL"
)

// ProcessingMergeStats summarises line-level outcomes from ThreeWayMerge.
type ProcessingMergeStats struct {
	TotalLines      int `json:"totalLines"`
	UnchangedLines  int `json:"unchangedLines"`
	UserEditedLines int `json:"userEditedLines"`
	NewResultLines  int `json:"newResultLines"`
	ConflictLines   int `json:"conflictLines"`
}

// ProcessingMergeResult holds the output of ThreeWayMerge.
type ProcessingMergeResult struct {
	MergedText      string               `json:"mergedText"`
	HasConflicts    bool                 `json:"hasConflicts"`
	ConflictDetails string               `json:"conflictDetails,omitempty"`
	ConflictCount   int                  `json:"conflictCount"`
	Stats           ProcessingMergeStats `json:"stats"`
}

// ThreeWayMerge performs a deterministic line-by-line three-way merge between a
// baseline extraction (base), user-edited text (userEdited), and a re-extracted
// result (newResult).
func ThreeWayMerge(
	base, userEdited, newResult string, strategy ProcessingMergeStrategy,
) *ProcessingMergeResult {
	baseLines := splitNormalizedLines(base)
	userLines := splitNormalizedLines(userEdited)
	newLines := splitNormalizedLines(newResult)
	maxLines := max(len(baseLines), len(userLines), len(newLines))

	result := &ProcessingMergeResult{
		Stats: ProcessingMergeStats{TotalLines: maxLines},
	}
	mergedLines := make([]string, 0, maxLines)
	var conflicts []string

	for i := range maxLines {
		line, desc, conflicted := resolveMergedLine(
			i+1,
			mergeLineAt(baseLines, i),
			mergeLineAt(userLines, i),
			mergeLineAt(newLines, i),
			strategy,
			&result.Stats,
		)
		mergedLines = append(mergedLines, line)
		if conflicted {
			result.HasConflicts = true
			if desc != "" {
				conflicts = append(conflicts, desc)
			}
		}
	}

	result.MergedText = strings.Join(mergedLines, "\n")
	result.ConflictCount = result.Stats.ConflictLines
	if len(conflicts) > 0 {
		result.ConflictDetails = strings.Join(conflicts, "\n")
	}
	return result
}

func resolveMergedLine(
	lineNum int,
	baseLine, userLine, newLine string,
	strategy ProcessingMergeStrategy,
	stats *ProcessingMergeStats,
) (string, string, bool) {
	if baseLine == userLine && userLine == newLine {
		stats.UnchangedLines++
		return baseLine, "", false
	}
	if baseLine == userLine {
		stats.NewResultLines++
		return newLine, "", false
	}
	if baseLine == newLine || userLine == newLine {
		stats.UserEditedLines++
		return userLine, "", false
	}
	stats.ConflictLines++
	merged, desc := resolveProcessingConflict(lineNum, userLine, newLine, strategy)
	return merged, desc, true
}

func resolveProcessingConflict(
	lineNum int, userLine, newLine string, strategy ProcessingMergeStrategy,
) (string, string) {
	linePrefix := "Line " + strconv.Itoa(lineNum) + ": "
	switch strategy {
	case ProcessingMergeKeepUserEdits:
		return userLine, linePrefix + "kept user edit"
	case ProcessingMergePreferNewResult:
		return newLine, linePrefix + "used new result"
	case ProcessingMergeManual:
		marker := "<<<<<<< USER_EDIT\n" + userLine + "\n=======\n" + newLine + "\n>>>>>>> NEW_RESULT"
		return marker, linePrefix + "requires manual resolution"
	default:
		return userLine, linePrefix + "kept user edit (default)"
	}
}

func splitNormalizedLines(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	return strings.Split(normalized, "\n")
}

func mergeLineAt(lines []string, index int) string {
	if index < len(lines) {
		return lines[index]
	}
	return ""
}
