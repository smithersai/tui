package observability

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestTraceRedactionBeforeExport(t *testing.T) {
	t.Cleanup(func() { require.NoError(t, Shutdown(context.Background())) })
	require.NoError(t, Configure(t.Context(), Config{TraceSampleRatio: 1}))
	recorder := tracetest.NewSpanRecorder()
	getState().tp.RegisterSpanProcessor(recorder)

	attrs := []attribute.KeyValue{
		attribute.String("codeplane.error", "canary-error"),
		attribute.String("http.url", "https://canary-user:canary-pass@example.org/?code=canary-code&page=2"),
		attribute.StringSlice("http.request.body", []string{`{"apiKey":"canary-key","page":2}`, `{"user_code":"canary-body"`}),
		attribute.String("request.headers.Authorization", "Bearer canary-token"),
		attribute.Int("http.status_code", 403),
	}
	_, span := StartSpan(t.Context(), "test", attrs...)
	RecordError(span, errors.New("canary-provider"))
	span.End()
	require.Equal(t, "canary-error", attrs[0].Value.AsString())
	require.Contains(t, attrs[2].Value.AsStringSlice()[0], "canary-key")

	ended := recorder.Ended()
	require.Len(t, ended, 1)
	raw := ended[0]
	require.NotContains(t, fmt.Sprint(raw.Attributes(), raw.Events(), raw.Status()), "canary")
	require.Equal(t, codes.Error, raw.Status().Code)
	require.Equal(t, "error", raw.Status().Description)
	require.Len(t, raw.Events(), 1)
	require.Equal(t, "exception", raw.Events()[0].Name)
	require.Contains(t, raw.Events()[0].Attributes, attribute.String("exception.type", "error"))
	require.Contains(t, raw.Attributes(), attribute.String("error.type", "error"))
	require.Contains(t, raw.Attributes(), attribute.Int("http.status_code", 403))

	recent := RecentSpans(1)
	require.Len(t, recent, 1)
	require.NotContains(t, fmt.Sprint(recent), "canary")
	require.Equal(t, redactedValue, recent[0].Attributes["codeplane.error"])
	require.Contains(t, recent[0].Attributes["http.url"], "page=2")
	require.Equal(t, "error", recent[0].StatusDescription)
	require.Equal(t, "error", recent[0].Events[0].Attributes["exception.type"])
}

func TestRecordErrorCategories(t *testing.T) {
	t.Cleanup(func() { require.NoError(t, Shutdown(context.Background())) })
	require.NoError(t, Configure(t.Context(), Config{TraceSampleRatio: 1}))
	RecordError(nil, errors.New("no span"))
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{fmt.Errorf("canary: %w", context.DeadlineExceeded), "timeout"},
		{fmt.Errorf("canary: %w", context.Canceled), "canceled"},
		{errors.Join(errors.New("canary"), os.ErrPermission), "permission_denied"},
		{&os.PathError{Op: "open", Path: "canary", Err: os.ErrNotExist}, "not_found"},
	} {
		_, span := StartSpan(t.Context(), "category")
		RecordError(span, tc.err)
		span.End()
		recent := RecentSpans(1)[0]
		require.Equal(t, tc.want, recent.StatusDescription)
		require.NotContains(t, fmt.Sprint(recent), "canary")
		if tc.err == nil {
			require.Empty(t, recent.Events)
			require.Equal(t, "Unset", recent.StatusCode)
		} else {
			require.Equal(t, tc.want, recent.Attributes["error.type"])
		}
	}
}

func TestRedactAuthenticationURLs(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		"https://canary:canary@example.org/api?code=canary&page=2#canary",
		"/api/device/auth/canary?device_code=canary&page=2",
		"/v1/device/%61uth/canary%2Fcanary?page=2",
		"/login?userCode=canary&state=canary&key=canary&sig=canary&page=2",
	} {
		got := RedactURLString(input)
		require.NotContains(t, got, "canary")
		require.Contains(t, got, "page=2")
	}
	for _, input := range []string{
		"https://canary@example.org/%xx",
		"https://example.org/?token=canary&bad=%xx",
		"mailto:canary@example.org",
		"https:/canary@example.org",
	} {
		require.Equal(t, redactedValue, RedactURLString(input))
	}
}

func TestRedactURLFieldsWithoutMutatingHeaders(t *testing.T) {
	t.Parallel()
	const raw = "https://canary@example.org/auth?code=canary&page=2"
	headers := http.Header{"Location": {raw}, "Referer": {raw}}
	safe := RedactHeaders(headers)
	for key, values := range headers {
		require.Equal(t, []string{raw}, values)
		require.NotContains(t, safe[key][0], "canary")
		require.Contains(t, safe[key][0], "page=2")
	}
	fields := RedactStringMap(map[string]string{"callbackURL": raw})
	require.NotContains(t, fields["callbackURL"], "canary")
	require.Contains(t, fields["callbackURL"], "page=2")
}

func TestSensitiveKeysAcrossFormats(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"X-API-Key", "accessToken", "token", "clientSecret", "device_code",
		"user-code", "code_verifier", "private.key", "Set-Cookie", "X-Amz-Signature",
		"proxy-authorization", "credentials", "refresh_token", "X-Auth-Token", "password",
	} {
		require.Equal(t, []string{redactedValue}, RedactHeaders(http.Header{key: {"canary"}})[key], key)
		require.Equal(t, redactedValue, RedactStringMap(map[string]string{key: "canary"})[key], key)
		form := url.Values{key: {"canary", "canary"}, "page": {"2"}}.Encode()
		output := RedactPayload("application/x-www-form-urlencoded", []byte(form))
		require.NotContains(t, output, "canary", key)
		require.Contains(t, output, "page=2", key)
	}
	input := `{"error":"expired","verification_uri_complete":"canary","nested":[{"deviceCode":"canary","verification_uri":"https://example.org/?code=canary"}]}`
	output := RedactPayload("application/problem+json", []byte(input))
	require.NotContains(t, output, "canary")
	require.Contains(t, output, "expired")
}

func TestOmitUnparseablePayloads(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		contentType string
		body        string
	}{
		{"application/json", `{"api_key":"canary"`},
		{"", `{"user_code":"canary"`},
		{"application/json", `"canary"`},
		{"application/json", `{"password":"canary","data":"` + strings.Repeat("x", 8192) + `"}`},
		{"application/x-www-form-urlencoded", "token=canary&arg=%xx"},
		{"application/x-www-form-urlencoded", "canary"},
		{"application/x-www-form-urlencoded", "=canary"},
		{"application/x-www-form-urlencoded", "token=canary&page=" + strings.Repeat("x", 8192)},
		{"text/plain", "canary"},
	} {
		require.Equal(t, redactedValue, RedactPayload(tc.contentType, []byte(tc.body)))
	}
	require.Empty(t, RedactPayload("", nil))
}
