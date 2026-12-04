package aiproviders

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"net/http"
)

// Error shape families of the providers' own APIs.
const (
	shapeAnthropic = "anthropic"
	shapeOpenAI    = "openai"
	shapeAWS       = "aws"
)

// shapeOf lists the providers whose SDKs read a known error shape; the
// OpenAI-compatible APIs answer with the OpenAI error object.
var shapeOf = map[string]string{
	SlugAnthropic:   shapeAnthropic,
	SlugBedrock:     shapeAWS,
	SlugSageMaker:   shapeAWS,
	SlugOpenAI:      shapeOpenAI,
	SlugAzureOpenAI: shapeOpenAI,
	SlugXAI:         shapeOpenAI,
	SlugDeepSeek:    shapeOpenAI,
	SlugGroq:        shapeOpenAI,
	SlugPerplexity:  shapeOpenAI,
	SlugTogether:    shapeOpenAI,
	SlugFireworks:   shapeOpenAI,
	SlugOpenRouter:  shapeOpenAI,
	SlugAnyscale:    shapeOpenAI,
	SlugDeepInfra:   shapeOpenAI,
}

// AWS error types, as the AWS services send them.
const (
	awsAccessDenied    = "AccessDeniedException"
	awsStreamException = "internalServerException"
)

// OpenAI error codes the gateway sends.
const (
	OpenAICodePolicyDenied = "sandbox_policy_denied"
	OpenAICodeStreamEnded  = "sandbox_gateway_stream_ended"
)

// GatewayDenyResponse is a 403 in the provider's own error shape, so its SDK
// raises a permission error and does not retry: Anthropic permission_error,
// the OpenAI error object, or AWS AccessDeniedException. ok is false for a
// provider with no known shape.
func GatewayDenyResponse(provider, message string) (status int, header http.Header, body []byte, ok bool) {
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	switch shapeOf[provider] {
	case shapeAnthropic:
		h.Set("X-Should-Retry", "false")
		return http.StatusForbidden, h, mustJSON(anthropicError("permission_error", message)), true
	case shapeOpenAI:
		h.Set("X-Should-Retry", "false")
		return http.StatusForbidden, h, mustJSON(openAIError("permission_denied", OpenAICodePolicyDenied, message)), true
	case shapeAWS:
		h.Set("X-Amzn-Errortype", awsAccessDenied)
		return http.StatusForbidden, h, mustJSON(map[string]string{"message": message}), true
	}
	return 0, nil, nil, false
}

// GatewayStreamError is the frame that ends a stream the gateway cut: an
// Anthropic SSE error event, an OpenAI SSE data line with an error object, or
// an AWS event-stream exception message. ok is false for a provider with no
// known shape.
func GatewayStreamError(provider, message string) (frame []byte, ok bool) {
	switch shapeOf[provider] {
	case shapeAnthropic:
		return sseFrame("error", mustJSON(anthropicError("api_error", message))), true
	case shapeOpenAI:
		return sseFrame("", mustJSON(openAIError("server_error", OpenAICodeStreamEnded, message))), true
	case shapeAWS:
		return eventStreamException(awsStreamException, mustJSON(map[string]string{"message": message})), true
	}
	return nil, false
}

func anthropicError(typ, message string) map[string]any {
	return map[string]any{"type": "error", "error": map[string]string{"type": typ, "message": message}}
}

func openAIError(typ, code, message string) map[string]any {
	return map[string]any{"error": map[string]any{"message": message, "type": typ, "param": nil, "code": code}}
}

func sseFrame(event string, data []byte) []byte {
	var b bytes.Buffer
	if event != "" {
		b.WriteString("event: " + event + "\n")
	}
	b.WriteString("data: ")
	b.Write(data)
	b.WriteString("\n\n")
	return b.Bytes()
}

// eventStreamException encodes one AWS event-stream exception message.
func eventStreamException(exceptionType string, payload []byte) []byte {
	var headers bytes.Buffer
	for _, kv := range [][2]string{
		{":message-type", "exception"},
		{":exception-type", exceptionType},
		{":content-type", "application/json"},
	} {
		headers.WriteByte(byte(len(kv[0])))
		headers.WriteString(kv[0])
		headers.WriteByte(7) // string value
		_ = binary.Write(&headers, binary.BigEndian, uint16(len(kv[1])))
		headers.WriteString(kv[1])
	}
	total := 12 + headers.Len() + len(payload) + 4
	msg := make([]byte, 0, total)
	msg = binary.BigEndian.AppendUint32(msg, uint32(total))         //nolint:gosec // a few hundred bytes
	msg = binary.BigEndian.AppendUint32(msg, uint32(headers.Len())) //nolint:gosec // a few hundred bytes
	msg = binary.BigEndian.AppendUint32(msg, crc32.ChecksumIEEE(msg))
	msg = append(msg, headers.Bytes()...)
	msg = append(msg, payload...)
	return binary.BigEndian.AppendUint32(msg, crc32.ChecksumIEEE(msg))
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only maps of strings are marshalled here
	}
	return b
}
