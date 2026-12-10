package fix

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/steveyegge/beads/internal/types"
)

func TestStaleClosedIssues_NoDatabase(t *testing.T) {
	// Create temp directory with .beads but no database
	tmpDir := t.TempDir()
	beadsDir := filepath.Join(tmpDir, ".beads")
	if err := os.MkdirAll(beadsDir, 0755); err != nil {
		t.Fatalf("failed to create .beads dir: %v", err)
	}

	// Should succeed without database
	err := StaleClosedIssues(tmpDir)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
}

func TestStaleClosedIssues_NoBeadsDir(t *testing.T) {
	tmpDir := t.TempDir()

	// Should fail without .beads directory
	err := StaleClosedIssues(tmpDir)
	if err == nil {
		t.Error("expected error for missing .beads directory")
	}
}

// TestSelectStaleClosedHoldsBackRetainedTypes pins the stale-closed-issues
// fix's selection: pinned beads and beads of a type types.retained names are
// held back and counted. The fix deletes row by row with no tombstone, so a
// retained bead is never its to take; an unset setting holds nothing back.
func TestSelectStaleClosedHoldsBackRetainedTypes(t *testing.T) {
	op := &types.Issue{ID: "bd-op", IssueType: types.IssueType("op")}
	task := &types.Issue{ID: "bd-task", IssueType: types.TypeTask}
	pinned := &types.Issue{ID: "bd-pinned", IssueType: types.IssueType("op"), Pinned: true}
	issues := []*types.Issue{op, task, pinned}

	deletable, skippedPinned, retained, _ := selectStaleClosed(issues, "op", "")
	if len(deletable) != 1 || deletable[0] != task || skippedPinned != 1 || retained != 1 {
		t.Errorf("selectStaleClosed(op retained) = %v, %d pinned, %d retained; want [bd-task], 1, 1", deletable, skippedPinned, retained)
	}
	deletable, skippedPinned, retained, _ = selectStaleClosed(issues, "", "")
	if len(deletable) != 2 || skippedPinned != 1 || retained != 0 {
		t.Errorf("selectStaleClosed(unset) = %v, %d pinned, %d retained; want 2 deletable, 1, 0", deletable, skippedPinned, retained)
	}
}

// TestSelectStaleClosedHoldsBackProtectedLabels pins the stale-closed-issues
// fix's selection for labels.protected: a bead that carries a listed label is
// held back and counted, and one that is both of a retained type and labelled
// counts once, as retained. A stored value the write check would refuse still
// protects the label its writer meant; an unset setting holds nothing back.
func TestSelectStaleClosedHoldsBackProtectedLabels(t *testing.T) {
	mr := &types.Issue{ID: "bd-mr", IssueType: types.TypeTask, Labels: []string{"gt:merge-request"}}
	task := &types.Issue{ID: "bd-task", IssueType: types.TypeTask, Labels: []string{"other"}}
	op := &types.Issue{ID: "bd-op", IssueType: types.IssueType("op"), Labels: []string{"gt:merge-request"}}
	issues := []*types.Issue{mr, task, op}

	for _, setting := range []string{"gt:merge-request", `["gt:merge-request"]`, "[gt:merge-request"} {
		deletable, _, retained, protected := selectStaleClosed(issues, "op", setting)
		if len(deletable) != 1 || deletable[0] != task || retained != 1 || protected != 1 {
			t.Errorf("selectStaleClosed(op retained, %q protected) = %v, %d retained, %d protected; want [bd-task], 1, 1", setting, deletable, retained, protected)
		}
	}
	deletable, _, retained, protected := selectStaleClosed(issues, "", "")
	if len(deletable) != 3 || retained != 0 || protected != 0 {
		t.Errorf("selectStaleClosed(unset) = %v, %d retained, %d protected; want 3 deletable, 0, 0", deletable, retained, protected)
	}
}
