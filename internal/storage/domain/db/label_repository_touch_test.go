package db

import (
	"errors"
	"regexp"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/steveyegge/beads/internal/storage/domain"
)

// TestLabelSQLRepositoryMutationsTouchIssueSnapshot pins the uow repository's
// GH#5442 statement order: a real label write stamps the owning row's
// updated_at before the derived event is recorded, and a label a create
// persists with the issue (PreserveUpdatedAt) leaves the accepted timestamp
// alone.
func TestLabelSQLRepositoryMutationsTouchIssueSnapshot(t *testing.T) {
	tests := []struct {
		name         string
		delete       bool
		useWisps     bool
		preserveTime bool
		labelTable   string
		eventTable   string
		issueTable   string
	}{
		{name: "insert issue label", labelTable: "labels", eventTable: "events", issueTable: "issues"},
		{name: "create constituent label preserves accepted timestamp", preserveTime: true, labelTable: "labels", eventTable: "events", issueTable: "issues"},
		{name: "delete wisp label", delete: true, useWisps: true, labelTable: "wisp_labels", eventTable: "wisp_events", issueTable: "wisps"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })

			mutation := "INSERT IGNORE INTO " + tt.labelTable
			if tt.delete {
				mutation = "DELETE FROM " + tt.labelTable
			}
			mock.ExpectExec(regexp.QuoteMeta(mutation)).WillReturnResult(sqlmock.NewResult(0, 1))
			if !tt.preserveTime {
				mock.ExpectExec("UPDATE "+tt.issueTable+" SET updated_at = \\? WHERE id = \\?").
					WithArgs(sqlmock.AnyArg(), "bd-test").
					WillReturnResult(sqlmock.NewResult(0, 1))
			}
			mock.ExpectQuery("SELECT id FROM " + tt.eventTable).
				WillReturnRows(sqlmock.NewRows([]string{"id"}))
			mock.ExpectExec("INSERT INTO " + tt.eventTable).WillReturnResult(sqlmock.NewResult(1, 1))

			repo := NewLabelSQLRepository(db)
			if tt.delete {
				err = repo.Delete(t.Context(), "bd-test", "priority", "tester", domain.LabelOpts{UseWispsTable: tt.useWisps})
			} else {
				err = repo.Insert(t.Context(), "bd-test", "priority", "tester", domain.LabelOpts{UseWispsTable: tt.useWisps, PreserveUpdatedAt: tt.preserveTime})
			}
			if err != nil {
				t.Fatalf("label mutation: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("missing snapshot touch: %v", err)
			}
		})
	}
}

// TestLabelSQLRepositoryTouchFailureAbortsTheMutation is the uow twin of
// issueops' TestLabelTouchFailureAbortsTheMutation: the updated_at stamp
// shares the label write's transaction, so a touch that fails must fail the
// mutation, and must fail before the derived event is recorded. The label
// write reports a real change and the touch UPDATE errors; a repository that
// swallowed the error would go on to the events statements, which sqlmock
// refuses as unexpected, so the returned error would not be the touch's.
func TestLabelSQLRepositoryTouchFailureAbortsTheMutation(t *testing.T) {
	touchErr := errors.New("stamp: engine unavailable")

	for _, tt := range []struct {
		name   string
		delete bool
	}{
		{name: "insert"},
		{name: "delete", delete: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })

			mutation := "INSERT IGNORE INTO labels"
			if tt.delete {
				mutation = "DELETE FROM labels"
			}
			mock.ExpectExec(regexp.QuoteMeta(mutation)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec("UPDATE issues SET updated_at = \\? WHERE id = \\?").
				WithArgs(sqlmock.AnyArg(), "bd-test").
				WillReturnError(touchErr)

			repo := NewLabelSQLRepository(db)
			if tt.delete {
				err = repo.Delete(t.Context(), "bd-test", "priority", "tester", domain.LabelOpts{})
			} else {
				err = repo.Insert(t.Context(), "bd-test", "priority", "tester", domain.LabelOpts{})
			}
			if !errors.Is(err, touchErr) {
				t.Fatalf("mutation error = %v, want the touch error %v", err, touchErr)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unmet expectations: %v", err)
			}
		})
	}
}
