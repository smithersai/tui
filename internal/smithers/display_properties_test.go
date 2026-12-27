package smithers

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func FuzzDisplayTemplateValue(f *testing.F) {
	f.Add("$1\n{props.name}")
	f.Add("")
	f.Add("結果")
	f.Fuzz(func(t *testing.T, value string) {
		got := renderTemplate("A{props.name}B{props.name}C", map[string]any{"name": value})
		require.Equal(t, "A"+value+"B"+value+"C", got)
	})
}

func FuzzDisplayPromptIdentifiers(f *testing.F) {
	f.Add([]byte{2, 1, 3, 2, 1})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, values []byte) {
		if len(values) > 512 {
			t.Skip()
		}
		var source strings.Builder
		var want []PromptProp
		seen := make(map[byte]bool)
		for _, value := range values {
			name := fmt.Sprintf("p_%d", value)
			source.WriteString("{props." + name + "}")
			if !seen[value] {
				want = append(want, PromptProp{Name: name, Type: "string"})
				seen[value] = true
			}
		}
		require.Equal(t, want, discoverPropsFromSource(source.String()))
	})
}

func FuzzDisplayTicketContent(f *testing.F) {
	f.Add("notes", "# Summary\n\n- 計画")
	f.Add("draft", "")
	f.Fuzz(func(t *testing.T, id, content string) {
		if id == "" || !utf8.ValidString(id) || !utf8.ValidString(content) {
			t.Skip()
		}
		want := Ticket{ID: id, Content: content}
		data, err := json.Marshal(want)
		require.NoError(t, err)
		got, err := parseTicketJSON(data)
		require.NoError(t, err)
		require.Equal(t, &want, got)
	})
}

func FuzzDisplayHeaderComposition(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6}, uint16(3))
	f.Add([]byte{}, uint16(0))
	f.Fuzz(func(t *testing.T, indices []byte, split uint16) {
		if len(indices) > 4096 {
			t.Skip()
		}
		statuses := []RunStatus{
			RunStatusRunning, RunStatusWaitingApproval, RunStatusWaitingEvent,
			RunStatusFailed, RunStatusFinished, RunStatusCancelled, "other",
		}
		runs := make([]RunSummary, len(indices))
		for i, v := range indices {
			runs[i].Status = statuses[int(v)%len(statuses)]
		}
		at := int(split) % (len(runs) + 1)
		a, b := SummariseRuns(runs[:at]), SummariseRuns(runs[at:])
		total := SummariseRuns(runs)
		require.Equal(t, a.ActiveRuns+b.ActiveRuns, total.ActiveRuns)
		require.Equal(t, a.PendingApprovals+b.PendingApprovals, total.PendingApprovals)
		require.LessOrEqual(t, total.PendingApprovals, total.ActiveRuns)
	})
}

func FuzzDisplayEventEnvelope(f *testing.F) {
	f.Add(uint32(13), "line\nbreak", true)
	f.Add(uint32(0), "東京", false)
	f.Fuzz(func(t *testing.T, seq uint32, node string, crlf bool) {
		if !utf8.ValidString(node) || len(node) > 8192 {
			t.Skip()
		}
		data, err := json.Marshal(RunEvent{NodeID: node, Type: "Progress"})
		require.NoError(t, err)
		body := fmt.Sprintf("id: %d\ndata: %s\n\n", seq, data)
		if crlf {
			body = strings.ReplaceAll(body, "\n", "\r\n")
		}
		events, cursor := readDisplayFrames(t, body, -1)
		require.Len(t, events, 1)
		require.Equal(t, int64(seq), cursor)
		require.Equal(t, node, events[0].NodeID)
		require.Equal(t, string(data), string(events[0].Raw))
	})
}

func FuzzDisplayLatencyPermutation(f *testing.F) {
	f.Add([]byte{220, 0, 1, 1, 7})
	f.Add([]byte{1})
	f.Fuzz(func(t *testing.T, samples []byte) {
		if len(samples) == 0 || len(samples) > 4096 {
			t.Skip()
		}
		values := make([]float64, len(samples))
		for i, x := range samples {
			values[i] = float64(x) / 4
		}
		reversed := slices.Clone(values)
		slices.Reverse(reversed)
		got := computeLatencyMetrics(values)
		require.Equal(t, got, computeLatencyMetrics(reversed))
		require.Equal(t, len(samples), got.Count)
		require.LessOrEqual(t, got.MinMs, got.P50Ms)
		require.LessOrEqual(t, got.P50Ms, got.P95Ms+1e-10)
		require.LessOrEqual(t, got.P95Ms, got.MaxMs+1e-10)
	})
}

func BenchmarkDisplayHeader(b *testing.B) {
	runs := make([]RunSummary, 1200)
	for i := range runs {
		runs[i].Status = []RunStatus{RunStatusRunning, RunStatusWaitingApproval, RunStatusFailed}[i%3]
	}
	b.ReportAllocs()
	for b.Loop() {
		if got := SummariseRuns(runs); got.ActiveRuns != 800 || got.PendingApprovals != 400 {
			b.Fatal(got)
		}
	}
}

func BenchmarkDisplayPromptDiscovery(b *testing.B) {
	text := strings.Repeat("# {props.name} {props.score}\n", 100)
	b.ReportAllocs()
	for b.Loop() {
		if props := discoverPropsFromSource(text); len(props) != 2 || props[1].Name != "score" {
			b.Fatal(props)
		}
	}
}

func BenchmarkDisplayPromptRendering(b *testing.B) {
	text := strings.Repeat("# {props.name} {props.score}\n", 100)
	props := map[string]any{"name": "Plan", "score": 42}
	want := strings.Repeat("# Plan 42\n", 100)
	b.ReportAllocs()
	for b.Loop() {
		if renderTemplate(text, props) != want {
			b.Fatal("unexpected rendering")
		}
	}
}

func BenchmarkDisplayEventBatch(b *testing.B) {
	var frames strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&frames, "id: %d\ndata: {\"type\":\"Progress\",\"attempt\":%d}\n\n", i, i)
	}
	text := frames.String()
	b.ReportAllocs()
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		ch := make(chan RunEvent, 100)
		cursor, err := parseSSEStream(b.Context(), strings.NewReader(text), 0, ch)
		if err != errSSEStreamDone || cursor != 100 || len(ch) != 100 {
			b.Fatalf("batch: %d, %v", cursor, err)
		}
	}
}

func BenchmarkDisplayLatency(b *testing.B) {
	values := make([]float64, 1024)
	for i := range values {
		values[i] = float64((i * 17) % 1024)
	}
	b.ReportAllocs()
	for b.Loop() {
		m := computeLatencyMetrics(slices.Clone(values))
		if m.Count != 1024 || m.P50Ms != 511.5 || m.MeanMs != 511.5 {
			b.Fatal(m)
		}
	}
}
