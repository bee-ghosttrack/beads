package domain

import (
	"context"
	"errors"
	"testing"

	"github.com/steveyegge/beads/internal/types"
)

// stubCountsDepRepo answers CountsByIssueIDs alone: one map for the durable
// table and one map or one error for the wisp table. It records which tables
// were read. Every other repository method is the embedded nil interface's,
// and CountsAcrossPlanes calls none of them.
type stubCountsDepRepo struct {
	DependencySQLRepository
	durable    map[string]*types.DependencyCounts
	wisp       map[string]*types.DependencyCounts
	durableErr error
	wispErr    error
	reads      []bool // UseWispsTable of each read, in order
}

func (r *stubCountsDepRepo) CountsByIssueIDs(_ context.Context, _ []string, opts DepCountsOpts) (map[string]*types.DependencyCounts, error) {
	r.reads = append(r.reads, opts.UseWispsTable)
	if opts.UseWispsTable {
		return r.wisp, r.wispErr
	}
	return r.durable, r.durableErr
}

func TestCountsAcrossPlanesSumsTheDurableAndTheWispTable(t *testing.T) {
	repo := &stubCountsDepRepo{
		durable: map[string]*types.DependencyCounts{
			"x": {DependencyCount: 1, DependentCount: 1},
			"q": {},
		},
		wisp: map[string]*types.DependencyCounts{
			"x": {DependentCount: 1},
			"r": {DependencyCount: 1}, // a wisp: the durable read has no row for it
			"q": nil,
		},
	}
	got, err := NewDependencyUseCase(repo).CountsAcrossPlanes(context.Background(), []string{"x", "r", "q"})
	if err != nil {
		t.Fatalf("CountsAcrossPlanes: %v", err)
	}
	want := map[string]types.DependencyCounts{
		"x": {DependencyCount: 1, DependentCount: 2},
		"r": {DependencyCount: 1},
		"q": {},
	}
	for id, w := range want {
		g := got[id]
		if g == nil || *g != w {
			t.Errorf("%s = %+v, want %+v", id, g, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d ids, want %d: %v", len(got), len(want), got)
	}
	if len(repo.reads) != 2 || repo.reads[0] || !repo.reads[1] {
		t.Errorf("reads (UseWispsTable) = %v, want the durable table then the wisp table", repo.reads)
	}
}

// A database made before the wisp tables has no wisp-plane edges: the
// durable counts are the answer, and the missing table is not an error.
func TestCountsAcrossPlanesReadsAMissingWispTableAsNoWispEdges(t *testing.T) {
	repo := &stubCountsDepRepo{
		durable: map[string]*types.DependencyCounts{"x": {DependencyCount: 1, DependentCount: 1}},
		wispErr: deleteMissingTable("wisp_dependencies"),
	}
	got, err := NewDependencyUseCase(repo).CountsAcrossPlanes(context.Background(), []string{"x"})
	if err != nil {
		t.Fatalf("CountsAcrossPlanes with no wisp table: %v", err)
	}
	if g := got["x"]; g == nil || g.DependencyCount != 1 || g.DependentCount != 1 {
		t.Errorf("x = %+v, want the durable counts 1, 1", g)
	}
}

// Any other failure of either read is the caller's to see: a count that
// silently left a table out is the defect this method exists to end.
func TestCountsAcrossPlanesReturnsAReadFailure(t *testing.T) {
	boom := errors.New("connection reset")
	for name, repo := range map[string]*stubCountsDepRepo{
		"durable": {durableErr: boom},
		"wisp":    {durable: map[string]*types.DependencyCounts{}, wispErr: boom},
	} {
		got, err := NewDependencyUseCase(repo).CountsAcrossPlanes(context.Background(), []string{"x"})
		if !errors.Is(err, boom) {
			t.Errorf("%s read failed: err = %v, want it to wrap %v", name, err, boom)
		}
		if got != nil {
			t.Errorf("%s read failed: got %v, want no counts", name, got)
		}
	}
}

func TestCountsAcrossPlanesOfNoIDsReadsNothing(t *testing.T) {
	repo := &stubCountsDepRepo{}
	got, err := NewDependencyUseCase(repo).CountsAcrossPlanes(context.Background(), nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("CountsAcrossPlanes(nil) = %v, %v; want an empty map", got, err)
	}
	if len(repo.reads) != 0 {
		t.Errorf("reads = %v, want none", repo.reads)
	}
}
