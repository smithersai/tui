package smithers

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func readDisplayFrames(t *testing.T, data string, initial int64) ([]RunEvent, int64) {
	t.Helper()
	ch := make(chan RunEvent, strings.Count(data, "\n")+1)
	cursor, err := parseSSEStream(t.Context(), strings.NewReader(data), initial, ch)
	require.ErrorIs(t, err, errSSEStreamDone)
	close(ch)
	var events []RunEvent
	for e := range ch {
		events = append(events, e)
	}
	return events, cursor
}

func TestDisplayCursorWithoutID(t *testing.T) {
	t.Parallel()
	events, cursor := readDisplayFrames(t, "data: {\"type\":\"Progress\"}\n\n", 42)
	require.Len(t, events, 1)
	require.Equal(t, 42, events[0].Seq)
	require.Equal(t, int64(42), cursor)
}

func TestDisplayCursorInvalidIDKeepsPriorDelivery(t *testing.T) {
	t.Parallel()
	events, cursor := readDisplayFrames(t, "id: 12\ndata: {}\n\nid: pending\ndata: {}\n\n", 3)
	require.Len(t, events, 2)
	require.Equal(t, 12, events[1].Seq)
	require.Equal(t, int64(12), cursor)
}

func TestDisplayCursorOverridesPayloadSequence(t *testing.T) {
	t.Parallel()
	events, _ := readDisplayFrames(t, "id: 0\ndata: {\"seq\":57}\n\n", -1)
	require.Len(t, events, 1)
	require.Zero(t, events[0].Seq)
	require.JSONEq(t, `{"seq":57}`, string(events[0].Raw))
}

func TestDisplayCursorUsesFinalFrameID(t *testing.T) {
	t.Parallel()
	events, cursor := readDisplayFrames(t, "id: 1\ndata: {}\nid: 9\n\n", 0)
	require.Len(t, events, 1)
	require.Equal(t, int64(9), cursor)
}

func TestDisplayCursorDoesNotCommitIncompleteFrame(t *testing.T) {
	t.Parallel()
	events, cursor := readDisplayFrames(t, "id: 5\ndata: {}\n\nid: 6\ndata: {}\n", 0)
	require.Len(t, events, 1)
	require.Equal(t, int64(5), cursor)
}

func TestDisplayMalformedFrameCannotMoveCursor(t *testing.T) {
	t.Parallel()
	events, cursor := readDisplayFrames(t, "id: 13\ndata: {\n\ndata: {}\n\n", 8)
	require.Len(t, events, 1)
	require.Equal(t, 8, events[0].Seq)
	require.Equal(t, int64(8), cursor)
}

func TestDisplayFiltersResetAfterUnrelatedEvent(t *testing.T) {
	t.Parallel()
	events, cursor := readDisplayFrames(t, "event: notice\nid: 10\ndata: {}\n\ndata: {\"type\":\"Done\"}\n\n", 5)
	require.Len(t, events, 1)
	require.Equal(t, "Done", events[0].Type)
	require.Equal(t, int64(5), cursor)
}

func TestDisplayEmptyFrameClearsMetadata(t *testing.T) {
	t.Parallel()
	events, cursor := readDisplayFrames(t, "event: unused\nid: 15\n\ndata: {}\n\n", 3)
	require.Len(t, events, 1)
	require.Equal(t, int64(3), cursor)
}

func TestDisplayCRLFAndFieldWhitespace(t *testing.T) {
	t.Parallel()
	events, cursor := readDisplayFrames(t, "event:\tsmithers \r\nid: 19 \r\ndata:{\"nodeId\":\"compile\"}\r\n\r\n", 2)
	require.Len(t, events, 1)
	require.Equal(t, "compile", events[0].NodeID)
	require.Equal(t, int64(19), cursor)
}

func TestDisplayRawDataRetainsIndentation(t *testing.T) {
	t.Parallel()
	events, _ := readDisplayFrames(t, "data:   {\"extra\": 1} \n\n", 0)
	require.Len(t, events, 1)
	require.Equal(t, `  {"extra": 1} `, string(events[0].Raw))
}

func TestDisplayCommentInsideMultilineData(t *testing.T) {
	t.Parallel()
	events, _ := readDisplayFrames(t, "data: {\"nodeId\":\"test\",\n: heartbeat\nretry: 200\ndata: \"attempt\":2}\n\n", 0)
	require.Len(t, events, 1)
	require.Equal(t, "test", events[0].NodeID)
	require.Equal(t, 2, events[0].Attempt)
	require.Equal(t, "{\"nodeId\":\"test\",\n\"attempt\":2}", string(events[0].Raw))
}

func TestDisplayReadFailureRetainsDeliveredCursor(t *testing.T) {
	t.Parallel()
	failure := errors.New("stream interrupted")
	reader := io.MultiReader(strings.NewReader("id: 7\ndata: {}\n\nid: 8\n"), iotest.ErrReader(failure))
	ch := make(chan RunEvent, 2)
	cursor, err := parseSSEStream(t.Context(), reader, 0, ch)
	require.ErrorIs(t, err, failure)
	require.Equal(t, int64(7), cursor)
	require.Len(t, ch, 1)
}

func TestDisplayEventSpanningTinyReads(t *testing.T) {
	t.Parallel()
	ch := make(chan RunEvent, 1)
	reader := iotest.OneByteReader(strings.NewReader("data: {\"nodeId\":\"結果\"}\n\n"))
	_, err := parseSSEStream(t.Context(), reader, 0, ch)
	require.ErrorIs(t, err, errSSEStreamDone)
	require.Len(t, ch, 1)
	require.Equal(t, "結果", (<-ch).NodeID)
}

func TestDisplayPendingErrorSurvivesEventChannelClosure(t *testing.T) {
	t.Parallel()
	stream := make(chan RunEvent)
	close(stream)
	failures := make(chan error, 1)
	failure := errors.New("run interrupted")
	failures <- failure
	require.Equal(t, RunEventErrorMsg{RunID: "r", Err: failure}, WaitForRunEvent("r", stream, failures)())
}

func TestDisplayDrainsBufferedEventsAfterBothChannelsClose(t *testing.T) {
	t.Parallel()
	stream := make(chan RunEvent, 1)
	event := RunEvent{Type: "Finished", Seq: 3}
	stream <- event
	close(stream)
	failures := make(chan error)
	close(failures)
	require.Equal(t, RunEventMsg{RunID: "r", Event: event}, WaitForRunEvent("r", stream, failures)())
	require.Equal(t, RunEventDoneMsg{RunID: "r"}, WaitForRunEvent("r", stream, failures)())
}

func TestDisplayRouteUsesSubscribedRunID(t *testing.T) {
	t.Parallel()
	stream := make(chan RunEvent, 1)
	event := RunEvent{RunID: "recorded", Type: "Progress"}
	stream <- event
	require.Equal(t, RunEventMsg{RunID: "view", Event: event}, WaitForRunEvent("view", stream, nil)())
}
