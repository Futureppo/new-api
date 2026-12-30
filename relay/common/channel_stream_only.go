package common

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/dto"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

var ErrChannelStreamOnly = errors.New("管理员已禁用非流式请求使用当前模型")

// IsClientStream uses the original request, even after an adaptor has changed
// IsStream for its upstream transport or for a previous attempt.
func (info *RelayInfo) IsClientStream() bool {
	switch info.RelayFormat {
	case types.RelayFormatOpenAIRealtime, types.RelayFormatMistralRealtime:
		return true
	}
	if !info.initialIsStream {
		return false
	}
	// These operations share a request type with streaming endpoints.
	switch info.RelayMode {
	case relayconstant.RelayModeModerations, relayconstant.RelayModeEmbeddings, relayconstant.RelayModeEdits:
		return false
	}
	path, _, _ := strings.Cut(info.RequestURLPath, "?")
	if path == "/v1/ocr" {
		return false
	}
	switch req := info.Request.(type) {
	case *dto.GeminiChatRequest:
		return strings.HasSuffix(path, ":streamGenerateContent") || strings.HasSuffix(path, ":generateContent")
	case *dto.VertexRequest:
		return req.Action == "streamGenerateContent" || req.Action == "streamRawPredict" || req.Action == "rawPredict"
	}
	return true
}

// WriteChannelStreamOnlyError emits only fixed, local protocol fields. Keep
// upstream error redaction enabled for every response received from a provider.
func WriteChannelStreamOnlyError(c *gin.Context, format types.RelayFormat) {
	if w, ok := c.Writer.(*relayResponseWriter); ok {
		resetKeywordResponse(c)
		c.Writer = w.ResponseWriter
		defer func() { c.Writer = w }()
	}
	c.Writer.Header().Del("Content-Length")
	message, code := ErrChannelStreamOnly.Error(), types.ErrorCodeChannelStreamOnly
	var body gin.H
	switch format {
	case types.RelayFormatClaude:
		body = gin.H{"type": "error", "error": types.ClaudeError{Type: "permission_error", Message: message}}
	case types.RelayFormatTask:
		if c.Request.URL.Path == "/v1/images/generations" {
			body = gin.H{"error": gin.H{"message": message, "type": "gmicloud_image_error", "code": code}}
		} else {
			body = gin.H{"message": message, "code": code, "data": nil}
		}
	case types.RelayFormatMjProxy:
		body = gin.H{"description": message, "type": "new_api_error", "code": code}
	default:
		body = gin.H{"error": gin.H{"message": message, "type": "invalid_request_error", "code": code}}
	}
	c.AbortWithStatusJSON(http.StatusForbidden, body)
}
