package common

import "github.com/QuantumNous/new-api/constant"

// EndpointInfo describes the default path and HTTP method for a built-in endpoint.
type EndpointInfo struct {
	Path   string `json:"path"`
	Method string `json:"method"`
}

var defaultEndpointInfoMap = map[constant.EndpointType]EndpointInfo{
	constant.EndpointTypeTavilySearch:          {Path: "/v1/search", Method: "POST"},
	constant.EndpointTypeTavilyExtract:         {Path: "/v1/extract", Method: "POST"},
	constant.EndpointTypeTavilyMap:             {Path: "/v1/map", Method: "POST"},
	constant.EndpointTypeTavilyCrawl:           {Path: "/v1/crawl", Method: "POST"},
	constant.EndpointTypeVertexNative:          {Path: "/v1/models/{model}:{action}", Method: "POST"},
	constant.EndpointTypeTypeSafeSystemOne:     {Path: "/v1/systemone", Method: "POST"},
	constant.EndpointTypeOpenAI:                {Path: "/v1/chat/completions", Method: "POST"},
	constant.EndpointTypeOpenAIResponse:        {Path: "/v1/responses", Method: "POST"},
	constant.EndpointTypeOpenAIResponseCompact: {Path: "/v1/responses/compact", Method: "POST"},
	constant.EndpointTypeOpenAIDecisions:       {Path: "/v1/decisions", Method: "POST"},
	constant.EndpointTypeGeminiDecisions:       {Path: "/v1beta/decisions", Method: "POST"},
	constant.EndpointTypeAnthropic:             {Path: "/v1/messages", Method: "POST"},
	constant.EndpointTypeGemini:                {Path: "/v1beta/models/{model}:generateContent", Method: "POST"},
	constant.EndpointTypeJinaRerank:            {Path: "/v1/rerank", Method: "POST"},
	constant.EndpointTypeCohereChat:            {Path: "/v1/chat/completions", Method: "POST"},
	constant.EndpointTypeCohereRerank:          {Path: "/v1/rerank", Method: "POST"},
	constant.EndpointTypeCohereEmbeddings:      {Path: "/v1/embeddings", Method: "POST"},
	constant.EndpointTypeImageGeneration:       {Path: "/v1/images/generations", Method: "POST"},
	constant.EndpointTypeEmbeddings:            {Path: "/v1/embeddings", Method: "POST"},
	constant.EndpointTypeModerations:           {Path: "/v1/moderations", Method: "POST"},
	constant.EndpointTypeOpenAIVideo:           {Path: "/v1/videos", Method: "POST"},
	constant.EndpointTypeBatchGeneration:       {Path: "/v1/batch/generations", Method: "POST"},
	constant.EndpointTypeAudioSpeech:           {Path: "/v1/audio/speech", Method: "POST"},
	constant.EndpointTypeAudioTranscription:    {Path: "/v1/audio/transcriptions", Method: "POST"},
}

// GetDefaultEndpointInfo returns the built-in default endpoint metadata.
func GetDefaultEndpointInfo(et constant.EndpointType) (EndpointInfo, bool) {
	info, ok := defaultEndpointInfoMap[et]
	return info, ok
}

// ChannelTestEndpointSupportsStream describes the channel test request, which
// may use a non-streaming sample even when a provider also supports streaming.
func ChannelTestEndpointSupportsStream(et constant.EndpointType) bool {
	switch et {
	case constant.EndpointTypeTavilySearch, constant.EndpointTypeTavilyExtract, constant.EndpointTypeTavilyMap, constant.EndpointTypeTavilyCrawl, constant.EndpointTypeVertexNative:
		return false
	case constant.EndpointTypeTypeSafeSystemOne, constant.EndpointTypeOpenAIDecisions, constant.EndpointTypeGeminiDecisions,
		constant.EndpointTypeOpenAIResponseCompact, constant.EndpointTypeModerations,
		constant.EndpointTypeEmbeddings, constant.EndpointTypeCohereEmbeddings,
		constant.EndpointTypeImageGeneration, constant.EndpointTypeJinaRerank,
		constant.EndpointTypeCohereRerank, constant.EndpointTypeOpenAIVideo,
		constant.EndpointTypeBatchGeneration, constant.EndpointTypeAudioSpeech,
		constant.EndpointTypeAudioTranscription:
		return false
	default:
		return true
	}
}
