package model

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// Codes 0..3 add an ID. Codes 4..9 activate indices -1..4 and 10..15
// close the same indices. These include both invalid boundaries.
var tabIDs = [...]string{"launcher", "run:a", "run:b", "run:c"}

// Model focus by ID, so removing an earlier tab never requires index
// arithmetic. Keep the original pointers to catch replacement on duplicate
// Add or accidental loss of a surviving tab's navigation state.
func checkTabTrace(t *testing.T, trace []byte) {
	t.Helper()
	tm := NewTabManager()
	ids := []string{"launcher"}
	focus := "launcher"
	original := map[string]*WorkspaceTab{"launcher": tm.Active()}

	check := func(prefix []byte) {
		t.Helper()
		tabs := tm.Tabs()
		if tm.Len() != len(ids) || len(tabs) != len(ids) {
			t.Fatalf("trace %x: expected %v, got length %d and %d tabs", prefix, ids, tm.Len(), len(tabs))
		}
		if tabs[0] == nil || tabs[0].Kind != TabKindLauncher || tabs[0].Closable {
			t.Fatalf("trace %x: launcher missing or closable", prefix)
		}
		for i, id := range ids {
			if tabs[i] == nil || tabs[i].ID != id || tabs[i] != original[id] {
				t.Fatalf("trace %x: expected original tab %q at %d, got %+v", prefix, id, i, tabs[i])
			}
		}
		for _, id := range tabIDs {
			want := slices.Index(ids, id)
			if idx, ok := tm.FindByID(id); idx != want || ok != (want >= 0) {
				t.Fatalf("trace %x: lookup %q got (%d,%t), expected index %d", prefix, id, idx, ok, want)
			}
		}
		idx := tm.ActiveIndex()
		if idx < 0 || idx >= len(ids) || ids[idx] != focus || tm.Active() != original[focus] {
			t.Fatalf("trace %x: expected focus %q in %v, got index %d", prefix, focus, ids, idx)
		}
	}

	check(nil)
	for step, raw := range trace {
		op := int(raw % 16)
		switch {
		case op < 4:
			id := tabIDs[op]
			tab := &WorkspaceTab{ID: id, Kind: TabKindRunInspect, Closable: true}
			if slices.Contains(ids, id) {
				focus = id
			} else {
				ids = append(ids, id)
				original[id] = tab
			}
			if got, want := tm.Add(tab), slices.Index(ids, id); got != want {
				t.Fatalf("trace %x: Add(%q) returned %d, want %d", trace[:step+1], id, got, want)
			}
		case op < 10:
			idx := op - 5
			if idx >= 0 && idx < len(ids) {
				focus = ids[idx]
			}
			tm.Activate(idx)
		default:
			idx := op - 11
			if idx > 0 && idx < len(ids) {
				if ids[idx] == focus {
					focus = ids[idx-1]
				}
				delete(original, ids[idx])
				ids = slices.Delete(ids, idx, idx+1)
			}
			tm.Close(idx)
		}
		check(trace[:step+1])
	}
}

func TestTabManagerAllTransitions(t *testing.T) {
	t.Parallel()
	// Each ordered subset of the three removable IDs is reachable by fresh
	// additions. For each possible focus, exercise every outgoing command.
	states := make(map[string]bool)
	edges := 0
	var visit func([]byte)
	visit = func(order []byte) {
		for focus := 0; focus <= len(order); focus++ {
			prefix := append(slices.Clone(order), byte(5+focus))
			states[string(prefix)] = true
			for op := range byte(16) {
				checkTabTrace(t, append(prefix, op))
				edges++
			}
		}
		for id := byte(1); id <= 3; id++ {
			if !slices.Contains(order, id) {
				visit(append(order, id))
			}
		}
	}
	visit(nil)
	// Ordered subsets times focus choices: 1 + 3*2 + 6*3 + 6*4.
	require.Len(t, states, 49)
	require.Equal(t, 784, edges)
}

func FuzzTabManager(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{1, 2, 3, 8, 12, 13, 1}) // Close before focus, then close focus and reopen.
	f.Add([]byte{1, 2, 1, 3, 2, 0})      // Duplicate activation and fresh addition.
	f.Add([]byte{4, 9, 10, 11, 15})      // Invalid indices and launcher protection.
	f.Fuzz(func(t *testing.T, trace []byte) {
		checkTabTrace(t, trace[:min(len(trace), 256)])
	})
}
