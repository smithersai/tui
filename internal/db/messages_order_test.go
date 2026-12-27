package db

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMessagesCreatedInSameSecond(t *testing.T) {
	ctx := t.Context()
	conn, err := Connect(ctx, t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })

	q := New(conn)
	_, err = q.CreateSession(ctx, CreateSessionParams{ID: "session", Title: "History"})
	require.NoError(t, err)
	for _, id := range []string{"b", "c", "a"} {
		_, err = q.CreateMessage(ctx, CreateMessageParams{ID: id, SessionID: "session", Role: "user", Parts: "[]"})
		require.NoError(t, err)
	}
	// Reproduce the tie without depending on wall-clock boundaries.
	_, err = conn.ExecContext(ctx, "UPDATE messages SET created_at = 100 WHERE session_id = 'session'")
	require.NoError(t, err)

	ids := func(messages []Message, err error) []string {
		require.NoError(t, err)
		var result []string
		for _, msg := range messages {
			result = append(result, msg.ID)
		}
		return result
	}
	require.Equal(t, []string{"b", "c", "a"}, ids(q.ListMessagesBySession(ctx, "session")))
	require.Equal(t, []string{"a", "c", "b"}, ids(q.ListUserMessagesBySession(ctx, "session")))
	require.Equal(t, []string{"a", "c", "b"}, ids(q.ListAllUserMessages(ctx)))
}
