package custd

import (
	"strings"
	"testing"
)

func TestThreeWayMergeAllCasesAndStrategies(t *testing.T) {
	base := "line1\r\nline2\rline3\nline4\nline5"
	user := "line1\nline2-user\nline3\nline4-agreed\nline5-user"
	reextract := "line1\nline2\nline3-new\nline4-agreed\nline5-new"

	t.Run("keep user edits", func(t *testing.T) {
		res := ThreeWayMerge(base, user, reextract, ProcessingMergeKeepUserEdits)
		if !res.HasConflicts || res.ConflictCount != 1 {
			t.Fatalf("conflicts = (%t, %d), want (true, 1)", res.HasConflicts, res.ConflictCount)
		}
		want := "line1\nline2-user\nline3-new\nline4-agreed\nline5-user"
		if res.MergedText != want {
			t.Fatalf("merged = %q, want %q", res.MergedText, want)
		}
		if res.Stats != (ProcessingMergeStats{
			TotalLines: 5, UnchangedLines: 1, UserEditedLines: 2, NewResultLines: 1, ConflictLines: 1,
		}) {
			t.Fatalf("stats = %+v", res.Stats)
		}
	})

	t.Run("prefer new result", func(t *testing.T) {
		res := ThreeWayMerge(base, user, reextract, ProcessingMergePreferNewResult)
		want := "line1\nline2-user\nline3-new\nline4-agreed\nline5-new"
		if res.MergedText != want {
			t.Fatalf("merged = %q, want %q", res.MergedText, want)
		}
	})

	t.Run("manual conflict markers", func(t *testing.T) {
		res := ThreeWayMerge(base, user, reextract, ProcessingMergeManual)
		if !strings.Contains(res.MergedText, "<<<<<<< USER_EDIT\nline5-user\n=======\nline5-new\n>>>>>>> NEW_RESULT") {
			t.Fatalf("missing conflict markers: %q", res.MergedText)
		}
		if !strings.Contains(res.ConflictDetails, "Line 5: requires manual resolution") {
			t.Fatalf("conflict details = %q", res.ConflictDetails)
		}
	})

	t.Run("default strategy and uneven lengths", func(t *testing.T) {
		res := ThreeWayMerge("a", "a", "a\nextra", ProcessingMergeStrategy(""))
		if res.HasConflicts || res.MergedText != "a\nextra" || res.Stats.NewResultLines != 1 {
			t.Fatalf("uneven merge = %+v", res)
		}
	})
}
