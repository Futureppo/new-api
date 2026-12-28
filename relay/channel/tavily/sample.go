package tavily

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/gin-gonic/gin"
)

// Use small samples for automatic health checks and explicit protocol tests.
func TestRequest(model string, endpoint constant.EndpointType, chat, stream bool) dto.Request {
	key, text := "url", "https://docs.tavily.com"
	options := gin.H{}
	switch endpoint {
	case constant.EndpointTypeTavilySearch:
		key, text = "query", "Tavily"
		options["max_results"] = 1
		options["search_depth"] = "basic"
	case constant.EndpointTypeTavilyExtract:
		key = "urls"
	default:
		options["limit"] = 1
	}
	if chat {
		raw, _ := common.Marshal(options)
		return &dto.GeneralOpenAIRequest{Model: model, Messages: []dto.Message{{Role: "user", Content: text}}, Tavily: raw, Stream: &stream, StreamOptions: &dto.StreamOptions{IncludeUsage: &stream}}
	}
	options[key] = text
	options["include_usage"] = true
	raw, _ := common.Marshal(options)
	var result dto.TavilyRequest
	_ = common.Unmarshal(raw, &result)
	return &result
}
