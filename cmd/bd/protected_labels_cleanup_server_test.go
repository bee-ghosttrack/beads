//go:build cgo

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestAdminCleanupServerModeKeepsProtectedLabels drives `bd admin cleanup`, a
// server-mode-only command, end to end against a Dolt sql-server: with
// labels.protected naming gt:merge-request, `--force` and `--ephemeral
// --force` delete the other closed beads and keep the labelled ones, on the
// issues plane and on the wisps plane, and report them as
// protected_label_skipped. A closed wisp is the row that matters most: the
// wisps table is dolt_ignored, so a deleted one cannot be recovered.
// `--cascade` is refused while the setting names a label, because the Deleter
// role expands a cascade to every dependent past the guarded selection.
func TestAdminCleanupServerModeKeepsProtectedLabels(t *testing.T) {
	skipIfNoDolt(t)
	t.Parallel()

	l := &migratePersonalServerLeg{t: t, bd: buildBDUnderTest(t), env: externalServerTestEnv(t)}
	dir, _ := l.initServerRepo("plc")
	l.run(dir, nil, "config", "set", "labels.protected", "gt:merge-request")

	closed := func(title string, args ...string) string {
		t.Helper()
		id := l.create(dir, title, args...)
		l.run(dir, nil, "close", id)
		return id
	}
	keptWisp := closed("labelled wisp", "--ephemeral", "--labels", "gt:merge-request")
	goneWisp := closed("plain wisp", "--ephemeral")
	keptIssue := closed("labelled issue", "--labels", "gt:merge-request")
	goneIssue := closed("plain issue")

	if out, err := l.runResult(dir, "admin", "cleanup", "--cascade", "--force"); err == nil ||
		!strings.Contains(out, "--cascade is refused") || !strings.Contains(out, "labels.protected") {
		t.Fatalf("bd admin cleanup --cascade --force: err = %v, want a refusal naming --cascade and labels.protected:\n%s", err, out)
	}
	if l.title(dir, goneIssue) == "" {
		t.Fatalf("bd admin cleanup --cascade --force deleted %s although it was refused", goneIssue)
	}

	report := func(args ...string) map[string]any {
		t.Helper()
		out := l.run(dir, nil, args...)
		start := strings.Index(out, "{")
		if start < 0 {
			t.Fatalf("bd %s printed no JSON object:\n%s", strings.Join(args, " "), out)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out[start:]), &got); err != nil {
			t.Fatalf("bd %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return got
	}

	wisps := report("admin", "cleanup", "--ephemeral", "--force", "--json")
	if wisps["deleted_count"] != float64(1) || wisps["protected_label_skipped"] != float64(1) {
		t.Errorf("bd admin cleanup --ephemeral --force --json = %v, want deleted_count 1 and protected_label_skipped 1", wisps)
	}
	if l.wispTitle(dir, keptWisp) == "" {
		t.Errorf("bd admin cleanup --ephemeral --force deleted %s, a closed wisp that carries a protected label", keptWisp)
	}
	if l.wispTitle(dir, goneWisp) != "" {
		t.Errorf("bd admin cleanup --ephemeral --force kept %s, which carries no protected label", goneWisp)
	}

	all := report("admin", "cleanup", "--force", "--json")
	if all["deleted_count"] != float64(1) || all["protected_label_skipped"] != float64(2) {
		t.Errorf("bd admin cleanup --force --json = %v, want deleted_count 1 and protected_label_skipped 2", all)
	}
	if l.title(dir, keptIssue) == "" {
		t.Errorf("bd admin cleanup --force deleted %s, a closed issue that carries a protected label", keptIssue)
	}
	if l.title(dir, goneIssue) != "" {
		t.Errorf("bd admin cleanup --force kept %s, which carries no protected label", goneIssue)
	}
	if l.wispTitle(dir, keptWisp) == "" {
		t.Errorf("bd admin cleanup --force deleted %s, a closed wisp that carries a protected label", keptWisp)
	}

	empty := report("admin", "cleanup", "--force", "--json")
	if empty["deleted_count"] != float64(0) || empty["protected_label_skipped"] != float64(2) {
		t.Errorf("bd admin cleanup --force --json with only protected beads left = %v, want deleted_count 0 and protected_label_skipped 2", empty)
	}
	text := l.run(dir, nil, "admin", "cleanup", "--force")
	if !strings.Contains(text, "Skipping 2 bead(s) carrying a protected label (labels.protected)") || !strings.Contains(text, "No closed issues to delete") {
		t.Errorf("bd admin cleanup --force with only protected beads left, want the skipping line and nothing to delete:\n%s", text)
	}
}
