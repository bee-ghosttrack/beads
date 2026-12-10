package doctor

import (
	"strings"
	"testing"
)

// TestCountStaleCleanableHoldsBackRetainedTypes pins the Stale Closed Issues
// check's count: rows of a type types.retained names are counted apart, since
// the check's own fix never deletes them; a check that counted them as
// cleanable would warn forever about rows nothing it suggests removes.
func TestCountStaleCleanableHoldsBackRetainedTypes(t *testing.T) {
	byType := map[string]int{"task": 3, "op": 2}
	if cleanable, retained := countStaleCleanable(byType, "op"); cleanable != 3 || retained != 2 {
		t.Errorf("countStaleCleanable(op retained) = %d, %d; want 3, 2", cleanable, retained)
	}
	if cleanable, retained := countStaleCleanable(byType, ""); cleanable != 5 || retained != 0 {
		t.Errorf("countStaleCleanable(unset) = %d, %d; want 5, 0", cleanable, retained)
	}
	if cleanable, retained := countStaleCleanable(map[string]int{"op": 2}, "op"); cleanable != 0 || retained != 2 {
		t.Errorf("countStaleCleanable(only retained) = %d, %d; want 0, 2", cleanable, retained)
	}
}

// TestStaleClosedCheckReportsRetainedRows pins what the check says once the
// count is split: nothing cleanable but retained rows is OK and says why they
// stay; cleanable rows warn and say how many retained ones the fix will keep.
func TestStaleClosedCheckReportsRetainedRows(t *testing.T) {
	ok := staleClosedCheckResult(0, 2, 0, 30)
	if ok.Status != StatusOK || ok.Message != "No stale closed issues" || ok.Detail == "" {
		t.Errorf("staleClosedCheckResult(0, 2) = %+v; want OK with a detail naming the retained rows", ok)
	}
	warn := staleClosedCheckResult(3, 2, 0, 30)
	if warn.Status != StatusWarning || warn.Message != "3 closed issue(s) older than 30 days" {
		t.Errorf("staleClosedCheckResult(3, 2) = %+v; want a warning counting only the cleanable rows", warn)
	}
	if none := staleClosedCheckResult(0, 0, 0, 30); none.Status != StatusOK || none.Detail != "" {
		t.Errorf("staleClosedCheckResult(0, 0) = %+v; want a plain OK", none)
	}
}

// TestCountStaleProtectedLeavesOutRetainedTypes pins how the check counts the
// rows labels.protected holds back: a labelled row of a retained type is
// already counted as retained, so it is left out, and the cleanable count the
// check warns with loses each row exactly once.
func TestCountStaleProtectedLeavesOutRetainedTypes(t *testing.T) {
	byType := map[string]int{"task": 2, "op": 1}
	if got := countStaleProtected(byType, "op"); got != 2 {
		t.Errorf("countStaleProtected(op retained) = %d; want 2, the labelled tasks alone", got)
	}
	if got := countStaleProtected(byType, ""); got != 3 {
		t.Errorf("countStaleProtected(unset) = %d; want 3", got)
	}
	if got := countStaleProtected(nil, "op"); got != 0 {
		t.Errorf("countStaleProtected(no labelled rows) = %d; want 0", got)
	}
}

// TestStaleClosedCheckResultNamesProtectedRows pins the check's answer for
// rows a protected label holds back: they never warn, because the fix never
// deletes them, and the detail names them beside the retained ones.
func TestStaleClosedCheckResultNamesProtectedRows(t *testing.T) {
	ok := staleClosedCheckResult(0, 0, 2, 30)
	if ok.Status != StatusOK || !strings.Contains(ok.Detail, "2 more carrying a protected label (labels.protected) are kept") {
		t.Errorf("staleClosedCheckResult(0, 0, 2) = %+v; want OK with a detail naming the protected rows", ok)
	}
	warn := staleClosedCheckResult(3, 1, 2, 30)
	if warn.Status != StatusWarning || !strings.Contains(warn.Message, "3 closed issue(s)") ||
		!strings.Contains(warn.Detail, "types.retained") || !strings.Contains(warn.Detail, "labels.protected") {
		t.Errorf("staleClosedCheckResult(3, 1, 2) = %+v; want a warning counting only the cleanable rows, with both kept kinds in the detail", warn)
	}
}
