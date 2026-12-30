package common

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	basecommon "github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestChannelStreamOnlyClientProtocols(t *testing.T) {
	on := basecommon.GetPointer(true)
	vertexWithStream := func(action string) *dto.VertexRequest {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/models/test:"+action, strings.NewReader(`{"stream":true}`))
		c.Request.Header.Set("Content-Type", "application/json")
		req, err := dto.ParseVertexRequest(c)
		require.NoError(t, err)
		return req
	}
	for _, tc := range []struct {
		path   string
		format types.RelayFormat
		req    dto.Request
		stream bool
	}{
		{"/v1/chat/completions", types.RelayFormatOpenAI, &dto.GeneralOpenAIRequest{}, false},
		{"/v1/completions", types.RelayFormatOpenAI, &dto.GeneralOpenAIRequest{Stream: on}, true},
		{"/v1/responses", types.RelayFormatOpenAIResponses, &dto.OpenAIResponsesRequest{Stream: on}, true},
		{"/v1/messages", types.RelayFormatClaude, &dto.ClaudeRequest{Stream: on}, true},
		{"/v1beta/models/gemini:generateContent", types.RelayFormatGemini, &dto.GeminiChatRequest{}, false},
		{"/v1beta/models/gemini:generateContent?alt=sse", types.RelayFormatGemini, &dto.GeminiChatRequest{}, true},
		{"/v1beta/models/gemini:streamGenerateContent", types.RelayFormatGemini, &dto.GeminiChatRequest{}, true},
		{"/v1beta/models/gemini:countTokens?alt=sse", types.RelayFormatGemini, &dto.GeminiChatRequest{}, false},
		{"/v1/models/gemini:streamGenerateContent", types.RelayFormatGemini, &dto.VertexRequest{Action: "streamGenerateContent"}, true},
		{"/v1/models/claude:streamRawPredict", types.RelayFormatGemini, &dto.VertexRequest{Action: "streamRawPredict"}, true},
		{"/v1/models/claude:rawPredict", types.RelayFormatGemini, vertexWithStream("rawPredict"), true},
		{"/v1/models/embedding:predict", types.RelayFormatGemini, vertexWithStream("predict"), false},
		{"/v1/realtime", types.RelayFormatOpenAIRealtime, &dto.BaseRequest{}, true},
		{"/v1/audio/transcriptions/realtime", types.RelayFormatMistralRealtime, &dto.MistralNativeRequest{}, true},
		{"/v1/audio/transcriptions", types.RelayFormatOpenAIAudio, &dto.AudioRequest{Stream: on}, true},
		{"/v1/audio/speech", types.RelayFormatOpenAIAudio, &dto.AudioRequest{StreamFormat: "sse"}, true},
		{"/v1/images/generations", types.RelayFormatOpenAIImage, &dto.ImageRequest{Stream: on}, true},
		{"/v1/moderations", types.RelayFormatOpenAI, &dto.GeneralOpenAIRequest{Stream: on}, false},
		{"/v1/ocr?extra=1", types.RelayFormatMistralNative, &dto.MistralNativeRequest{Stream: true}, false},
		{"/v1/videos", types.RelayFormatTask, nil, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, nil)
			info, err := GenRelayInfo(c, tc.format, tc.req, nil)
			require.NoError(t, err)
			require.Equal(t, tc.stream, info.IsClientStream())
			info.IsStream = !tc.stream
			require.Equal(t, tc.stream, info.IsClientStream(), "upstream transport cannot change client intent")
		})
	}
}

func TestChannelStreamOnlyDoesNotExposeUpstreamErrors(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	basecommon.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{StreamOnly: true})
	InstallRelayResponseWriter(c)
	c.JSON(http.StatusForbidden, gin.H{"error": gin.H{
		"code": types.ErrorCodeChannelStreamOnly, "message": "private upstream details", "provider": "private",
	}})
	require.NotContains(t, recorder.Body.String(), "private")
	require.NotContains(t, recorder.Body.String(), ErrChannelStreamOnly.Error())
}
