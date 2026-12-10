package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/steveyegge/beads/internal/types"
	"github.com/steveyegge/beads/issueops"
)

// TestSelectCleanupCandidatesHoldsBackProtectedLabels pins `bd admin
// cleanup`'s selection for labels.protected: a closed issue that carries a
// listed label is held back and counted, beside the pinned and the retained
// ones, and one that is both of a retained type and labelled counts once, as
// retained. An unset setting holds nothing back.
func TestSelectCleanupCandidatesHoldsBackProtectedLabels(t *testing.T) {
	mr := &types.Issue{ID: "bd-mr", IssueType: types.TypeTask, Labels: []string{"other", "gt:merge-request"}}
	task := &types.Issue{ID: "bd-task", IssueType: types.TypeTask, Labels: []string{"other"}}
	pinned := &types.Issue{ID: "bd-pinned", IssueType: types.TypeTask, Pinned: true, Labels: []string{"gt:merge-request"}}
	op := &types.Issue{ID: "bd-op", IssueType: types.IssueType("op"), Labels: []string{"gt:merge-request"}}
	closed := []*types.Issue{mr, task, pinned, op}

	got, err := selectCleanupCandidates(closed, "op", "gt:merge-request", false)
	if err != nil {
		t.Fatalf("selectCleanupCandidates: %v", err)
	}
	if !slices.Equal(got.IDs, []string{"bd-task"}) || got.Pinned != 1 || got.RetentionRequired != 1 || got.ProtectedLabel != 1 {
		t.Errorf("selectCleanupCandidates(op retained, gt:merge-request protected) = %+v; want ids [bd-task], 1 pinned, 1 retained, 1 protected", got)
	}

	got, err = selectCleanupCandidates(closed, "", "", false)
	if err != nil {
		t.Fatalf("selectCleanupCandidates(unset): %v", err)
	}
	if !slices.Equal(got.IDs, []string{"bd-mr", "bd-task", "bd-op"}) || got.ProtectedLabel != 0 {
		t.Errorf("selectCleanupCandidates(unset) = %+v; want ids [bd-mr bd-task bd-op] and nothing protected", got)
	}

	// A stored value the write check would refuse still protects the label
	// its writer meant, as on every other door.
	got, err = selectCleanupCandidates(closed, "", "[gt:merge-request", false)
	if err != nil {
		t.Fatalf("selectCleanupCandidates(malformed): %v", err)
	}
	if !slices.Equal(got.IDs, []string{"bd-task"}) || got.ProtectedLabel != 2 {
		t.Errorf("selectCleanupCandidates(malformed value) = %+v; want ids [bd-task] and 2 protected", got)
	}
}

// TestSelectCleanupCandidatesRefusesCascadeWhileLabelsAreProtected pins the
// --cascade refusal: the Deleter role expands a cascade to every parent-child
// descendant past the selection, so it could delete a labelled issue the
// selection just held back.
func TestSelectCleanupCandidatesRefusesCascadeWhileLabelsAreProtected(t *testing.T) {
	task := &types.Issue{ID: "bd-task", IssueType: types.TypeTask}
	_, err := selectCleanupCandidates([]*types.Issue{task}, "", "gt:merge-request", true)
	if err == nil || !strings.Contains(err.Error(), "--cascade") || !strings.Contains(err.Error(), issueops.SettingKeyLabelsProtected) {
		t.Errorf("selectCleanupCandidates(cascade, gt:merge-request protected) error = %v; want a refusal naming --cascade and %s", err, issueops.SettingKeyLabelsProtected)
	}
	if _, err := selectCleanupCandidates([]*types.Issue{task}, "", "[]", true); err != nil {
		t.Errorf("selectCleanupCandidates(cascade, [] protected) = %v; want no refusal, because [] names no label", err)
	}
}

// TestCleanupReportCarriesWhatWasHeldBack pins the --json members `bd admin
// cleanup` adds to the delete's answer: each count appears only when it is
// not 0, so a workspace with neither setting sees the shape it always did.
func TestCleanupReportCarriesWhatWasHeldBack(t *testing.T) {
	if got := cleanupReport(cleanupSelection{}); got != nil {
		t.Errorf("cleanupReport(nothing held) = %v; want nil", got)
	}
	got := cleanupReport(cleanupSelection{ProtectedLabel: 2})
	if len(got) != 1 || got["protected_label_skipped"] != 2 {
		t.Errorf("cleanupReport(2 protected) = %v; want only protected_label_skipped 2", got)
	}
	got = cleanupReport(cleanupSelection{RetentionRequired: 3, ProtectedLabel: 1})
	if len(got) != 2 || got["retention_required"] != 3 || got["protected_label_skipped"] != 1 {
		t.Errorf("cleanupReport(3 retained, 1 protected) = %v; want both counts", got)
	}
	got = cleanupReport(cleanupSelection{RetentionRequired: 3})
	if len(got) != 1 || got["retention_required"] != 3 {
		t.Errorf("cleanupReport(3 retained) = %v; want only retention_required 3", got)
	}
}
