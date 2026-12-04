package aiproviders

import (
	"encoding/binary"
	"hash/crc32"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGatewayDenyResponse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		provider, retry, errType, body string
	}{
		{SlugAnthropic, "false", "", `{"type":"error","error":{"type":"permission_error","message":"blocked"}}`},
		{SlugOpenAI, "false", "", `{"error":{"message":"blocked","type":"permission_denied","param":null,"code":"sandbox_policy_denied"}}`},
		{SlugAzureOpenAI, "false", "", `{"error":{"message":"blocked","type":"permission_denied","param":null,"code":"sandbox_policy_denied"}}`},
		{SlugGroq, "false", "", `{"error":{"message":"blocked","type":"permission_denied","param":null,"code":"sandbox_policy_denied"}}`},
		{SlugBedrock, "", "AccessDeniedException", `{"message":"blocked"}`},
		{SlugSageMaker, "", "AccessDeniedException", `{"message":"blocked"}`},
	}
	for _, tt := range tests {
		st, h, body, ok := GatewayDenyResponse(tt.provider, "blocked")
		require.True(t, ok, tt.provider)
		assert.Equal(t, http.StatusForbidden, st, tt.provider)
		assert.Equal(t, "application/json", h.Get("Content-Type"), tt.provider)
		assert.Equal(t, tt.retry, h.Get("X-Should-Retry"), tt.provider)
		assert.Equal(t, tt.errType, h.Get("X-Amzn-Errortype"), tt.provider)
		assert.JSONEq(t, tt.body, string(body), tt.provider)
	}
	for _, p := range []string{"", SlugGoogle, SlugMistral, SlugCohere, "unknown"} {
		_, _, _, ok := GatewayDenyResponse(p, "blocked")
		assert.False(t, ok, p)
	}
}

func TestGatewayOverloadResponse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		provider             string
		status               int
		retry, errType, body string
	}{
		{SlugAnthropic, 529, "true", "", `{"type":"error","error":{"type":"overloaded_error","message":"busy"}}`},
		{SlugOpenAI, 503, "true", "", `{"error":{"message":"busy","type":"server_error","param":null,"code":"sandbox_gateway_overloaded"}}`},
		{SlugAzureOpenAI, 503, "true", "", `{"error":{"message":"busy","type":"server_error","param":null,"code":"sandbox_gateway_overloaded"}}`},
		{SlugDeepSeek, 503, "true", "", `{"error":{"message":"busy","type":"server_error","param":null,"code":"sandbox_gateway_overloaded"}}`},
		{SlugBedrock, 503, "", "ServiceUnavailableException", `{"message":"busy"}`},
		{SlugSageMaker, 503, "", "ServiceUnavailable", `{"Message":"busy"}`},
	}
	for _, tt := range tests {
		st, h, body, ok := GatewayOverloadResponse(tt.provider, "busy")
		require.True(t, ok, tt.provider)
		assert.Equal(t, tt.status, st, tt.provider)
		assert.Equal(t, "application/json", h.Get("Content-Type"), tt.provider)
		assert.Equal(t, tt.retry, h.Get("X-Should-Retry"), tt.provider)
		assert.Equal(t, tt.errType, h.Get("X-Amzn-Errortype"), tt.provider)
		assert.JSONEq(t, tt.body, string(body), tt.provider)
		assert.Equal(t, "2", h.Get("Retry-After"), tt.provider)
		wantMs := ""
		if tt.retry == "true" {
			wantMs = "2000"
		}
		assert.Equal(t, wantMs, h.Get("Retry-After-Ms"), tt.provider)
	}
	for _, p := range []string{"", SlugGoogle, SlugMistral, SlugCohere, "unknown"} {
		_, _, _, ok := GatewayOverloadResponse(p, "busy")
		assert.False(t, ok, p)
	}
}

func TestGatewayStreamError(t *testing.T) {
	t.Parallel()
	f, ok := GatewayStreamError(SlugAnthropic, "cut")
	require.True(t, ok)
	assert.Equal(t, "event: error\ndata: {\"error\":{\"message\":\"cut\",\"type\":\"api_error\"},\"type\":\"error\"}\n\n", string(f))

	f, ok = GatewayStreamError(SlugOpenAI, "cut")
	require.True(t, ok)
	assert.Equal(t, "data: {\"error\":{\"code\":\"sandbox_gateway_stream_ended\",\"message\":\"cut\",\"param\":null,\"type\":\"server_error\"}}\n\n", string(f))

	f, ok = GatewayStreamError(SlugBedrock, "cut")
	require.True(t, ok)
	headers, payload := decodeEventStream(t, f)
	assert.Equal(t, map[string]string{":message-type": "exception", ":exception-type": "internalServerException", ":content-type": "application/json"}, headers)
	assert.JSONEq(t, `{"message":"cut"}`, string(payload))

	for _, p := range []string{"", SlugGoogle, "unknown"} {
		_, ok := GatewayStreamError(p, "cut")
		assert.False(t, ok, p)
	}
}

// decodeEventStream checks the lengths and both CRCs of one message and returns its string headers and payload.
func decodeEventStream(t *testing.T, m []byte) (map[string]string, []byte) {
	t.Helper()
	require.GreaterOrEqual(t, len(m), 16)
	total := binary.BigEndian.Uint32(m[0:4])
	hlen := binary.BigEndian.Uint32(m[4:8])
	require.EqualValues(t, len(m), total)
	require.Equal(t, crc32.ChecksumIEEE(m[0:8]), binary.BigEndian.Uint32(m[8:12]), "prelude CRC")
	require.Equal(t, crc32.ChecksumIEEE(m[:len(m)-4]), binary.BigEndian.Uint32(m[len(m)-4:]), "message CRC")
	hs := m[12 : 12+hlen]
	headers := map[string]string{}
	for len(hs) > 0 {
		n := int(hs[0])
		name := string(hs[1 : 1+n])
		require.EqualValues(t, 7, hs[1+n], "string header")
		vlen := int(binary.BigEndian.Uint16(hs[2+n : 4+n]))
		headers[name] = string(hs[4+n : 4+n+vlen])
		hs = hs[4+n+vlen:]
	}
	return headers, m[12+hlen : len(m)-4]
}
