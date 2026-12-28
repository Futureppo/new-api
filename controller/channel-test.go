package controller

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/vertexmodel"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/relay/channel/bilibili"
	"github.com/QuantumNous/new-api/relay/channel/bilibili_web"
	"github.com/QuantumNous/new-api/relay/channel/gmicloud"
	"github.com/QuantumNous/new-api/relay/channel/mistral"
	"github.com/QuantumNous/new-api/relay/channel/tavily"
	vertexchannel "github.com/QuantumNous/new-api/relay/channel/vertex"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/samber/lo"
	"github.com/tidwall/gjson"

	"github.com/gin-gonic/gin"
)

type testResult struct {
	context         *gin.Context
	localErr        error
	newAPIError     *types.NewAPIError
	rateLimit       *channelRateLimitInfo
	upstreamModel   string
	usage           *dto.Usage
	responseSummary *channelTestResponseSummary
}

type channelTestResponseSummary struct {
	ContentType string `json:"content_type"`
	Bytes       int    `json:"bytes"`
}

type channelRateLimitInfo struct {
	Provider                      string `json:"provider"`
	Model                         string `json:"model"`
	Tier                          string `json:"tier,omitempty"`
	LimitRequests                 string `json:"limit_requests,omitempty"`
	LimitTokens                   string `json:"limit_tokens,omitempty"`
	RemainingRequests             string `json:"remaining_requests,omitempty"`
	RemainingTokens               string `json:"remaining_tokens,omitempty"`
	ResetRequests                 string `json:"reset_requests,omitempty"`
	ResetTokens                   string `json:"reset_tokens,omitempty"`
	LimitProjectTokens            string `json:"limit_project_tokens,omitempty"`
	RemainingProjectTokens        string `json:"remaining_project_tokens,omitempty"`
	ResetProjectTokens            string `json:"reset_project_tokens,omitempty"`
	LimitInputTokens              string `json:"limit_input_tokens,omitempty"`
	RemainingInputTokens          string `json:"remaining_input_tokens,omitempty"`
	ResetInputTokens              string `json:"reset_input_tokens,omitempty"`
	LimitOutputTokens             string `json:"limit_output_tokens,omitempty"`
	RemainingOutputTokens         string `json:"remaining_output_tokens,omitempty"`
	ResetOutputTokens             string `json:"reset_output_tokens,omitempty"`
	LimitPriorityInputTokens      string `json:"limit_priority_input_tokens,omitempty"`
	RemainingPriorityInputTokens  string `json:"remaining_priority_input_tokens,omitempty"`
	ResetPriorityInputTokens      string `json:"reset_priority_input_tokens,omitempty"`
	LimitPriorityOutputTokens     string `json:"limit_priority_output_tokens,omitempty"`
	RemainingPriorityOutputTokens string `json:"remaining_priority_output_tokens,omitempty"`
	ResetPriorityOutputTokens     string `json:"reset_priority_output_tokens,omitempty"`
}

type openAIRateLimitTierRule struct {
	Model              string
	LimitRequests      string
	LimitTokens        string
	LimitProjectTokens string
	Tier               string
}

// Keep this table conservative: only add model-specific entries when OpenAI
// exposes a stable public mapping from limits to usage tiers.
var openAIRateLimitTierRules = []openAIRateLimitTierRule{}

func isOfficialProviderChannel(channel *model.Channel, channelType int, host string) bool {
	if channel == nil || channel.Type != channelType {
		return false
	}
	baseURL := strings.TrimSpace(channel.GetBaseURL())
	if baseURL == "" && channel.Type >= 0 && channel.Type < len(constant.ChannelBaseURLs) {
		baseURL = strings.TrimSpace(constant.ChannelBaseURLs[channel.Type])
	}
	if baseURL == "" {
		return false
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Hostname(), host)
}

func isOfficialOpenAIChannel(channel *model.Channel) bool {
	return isOfficialProviderChannel(channel, constant.ChannelTypeOpenAI, "api.openai.com")
}

func isOfficialAnthropicChannel(channel *model.Channel) bool {
	return isOfficialProviderChannel(channel, constant.ChannelTypeAnthropic, "api.anthropic.com")
}

func rateLimitHeaderValue(headers http.Header, name string) string {
	return strings.TrimSpace(headers.Get(name))
}

func normalizeOpenAIRateLimitValue(value string) string {
	return strings.ReplaceAll(strings.TrimSpace(value), ",", "")
}

func inferOpenAIRateLimitTier(modelName string, info *channelRateLimitInfo) string {
	if info == nil {
		return ""
	}
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		modelName = strings.TrimSpace(info.Model)
	}
	for _, rule := range openAIRateLimitTierRules {
		if !strings.EqualFold(strings.TrimSpace(rule.Model), modelName) {
			continue
		}
		matched := false
		if rule.LimitRequests != "" {
			matched = true
			if normalizeOpenAIRateLimitValue(rule.LimitRequests) != normalizeOpenAIRateLimitValue(info.LimitRequests) {
				continue
			}
		}
		if rule.LimitTokens != "" {
			matched = true
			if normalizeOpenAIRateLimitValue(rule.LimitTokens) != normalizeOpenAIRateLimitValue(info.LimitTokens) {
				continue
			}
		}
		if rule.LimitProjectTokens != "" {
			matched = true
			if normalizeOpenAIRateLimitValue(rule.LimitProjectTokens) != normalizeOpenAIRateLimitValue(info.LimitProjectTokens) {
				continue
			}
		}
		if matched {
			return strings.TrimSpace(rule.Tier)
		}
	}
	return ""
}

func hasChannelRateLimitInfo(info *channelRateLimitInfo) bool {
	if info == nil {
		return false
	}
	return info.LimitRequests != "" ||
		info.LimitTokens != "" ||
		info.RemainingRequests != "" ||
		info.RemainingTokens != "" ||
		info.ResetRequests != "" ||
		info.ResetTokens != "" ||
		info.LimitProjectTokens != "" ||
		info.RemainingProjectTokens != "" ||
		info.ResetProjectTokens != "" ||
		info.LimitInputTokens != "" ||
		info.RemainingInputTokens != "" ||
		info.ResetInputTokens != "" ||
		info.LimitOutputTokens != "" ||
		info.RemainingOutputTokens != "" ||
		info.ResetOutputTokens != "" ||
		info.LimitPriorityInputTokens != "" ||
		info.RemainingPriorityInputTokens != "" ||
		info.ResetPriorityInputTokens != "" ||
		info.LimitPriorityOutputTokens != "" ||
		info.RemainingPriorityOutputTokens != "" ||
		info.ResetPriorityOutputTokens != ""
}

func extractOpenAIRateLimitInfo(channel *model.Channel, modelName string, headers http.Header) *channelRateLimitInfo {
	if channel == nil || headers == nil || (!isOfficialOpenAIChannel(channel) && channel.Type != constant.ChannelTypeAzure) {
		return nil
	}

	info := &channelRateLimitInfo{
		Provider:               "openai",
		Model:                  strings.TrimSpace(modelName),
		LimitRequests:          rateLimitHeaderValue(headers, "x-ratelimit-limit-requests"),
		LimitTokens:            rateLimitHeaderValue(headers, "x-ratelimit-limit-tokens"),
		RemainingRequests:      rateLimitHeaderValue(headers, "x-ratelimit-remaining-requests"),
		RemainingTokens:        rateLimitHeaderValue(headers, "x-ratelimit-remaining-tokens"),
		ResetRequests:          rateLimitHeaderValue(headers, "x-ratelimit-reset-requests"),
		ResetTokens:            rateLimitHeaderValue(headers, "x-ratelimit-reset-tokens"),
		LimitProjectTokens:     rateLimitHeaderValue(headers, "x-ratelimit-limit-project-tokens"),
		RemainingProjectTokens: rateLimitHeaderValue(headers, "x-ratelimit-remaining-project-tokens"),
		ResetProjectTokens:     rateLimitHeaderValue(headers, "x-ratelimit-reset-project-tokens"),
	}

	if !hasChannelRateLimitInfo(info) {
		return nil
	}
	if channel.Type == constant.ChannelTypeAzure {
		info.Provider = "azure"
	} else {
		info.Tier = inferOpenAIRateLimitTier(modelName, info)
	}
	return info
}

func extractAnthropicRateLimitInfo(channel *model.Channel, modelName string, headers http.Header) *channelRateLimitInfo {
	if channel == nil || (!isOfficialAnthropicChannel(channel) && channel.Type != constant.ChannelTypeAzure) || headers == nil {
		return nil
	}

	info := &channelRateLimitInfo{
		Provider:                      "anthropic",
		Model:                         strings.TrimSpace(modelName),
		LimitRequests:                 rateLimitHeaderValue(headers, "anthropic-ratelimit-requests-limit"),
		RemainingRequests:             rateLimitHeaderValue(headers, "anthropic-ratelimit-requests-remaining"),
		ResetRequests:                 rateLimitHeaderValue(headers, "anthropic-ratelimit-requests-reset"),
		LimitTokens:                   rateLimitHeaderValue(headers, "anthropic-ratelimit-tokens-limit"),
		RemainingTokens:               rateLimitHeaderValue(headers, "anthropic-ratelimit-tokens-remaining"),
		ResetTokens:                   rateLimitHeaderValue(headers, "anthropic-ratelimit-tokens-reset"),
		LimitInputTokens:              rateLimitHeaderValue(headers, "anthropic-ratelimit-input-tokens-limit"),
		RemainingInputTokens:          rateLimitHeaderValue(headers, "anthropic-ratelimit-input-tokens-remaining"),
		ResetInputTokens:              rateLimitHeaderValue(headers, "anthropic-ratelimit-input-tokens-reset"),
		LimitOutputTokens:             rateLimitHeaderValue(headers, "anthropic-ratelimit-output-tokens-limit"),
		RemainingOutputTokens:         rateLimitHeaderValue(headers, "anthropic-ratelimit-output-tokens-remaining"),
		ResetOutputTokens:             rateLimitHeaderValue(headers, "anthropic-ratelimit-output-tokens-reset"),
		LimitPriorityInputTokens:      rateLimitHeaderValue(headers, "anthropic-priority-input-tokens-limit"),
		RemainingPriorityInputTokens:  rateLimitHeaderValue(headers, "anthropic-priority-input-tokens-remaining"),
		ResetPriorityInputTokens:      rateLimitHeaderValue(headers, "anthropic-priority-input-tokens-reset"),
		LimitPriorityOutputTokens:     rateLimitHeaderValue(headers, "anthropic-priority-output-tokens-limit"),
		RemainingPriorityOutputTokens: rateLimitHeaderValue(headers, "anthropic-priority-output-tokens-remaining"),
		ResetPriorityOutputTokens:     rateLimitHeaderValue(headers, "anthropic-priority-output-tokens-reset"),
	}

	if !hasChannelRateLimitInfo(info) {
		return nil
	}
	if channel.Type == constant.ChannelTypeAzure {
		info.Provider = "azure"
	}
	return info
}

func extractChannelRateLimitInfo(channel *model.Channel, modelName string, headers http.Header) *channelRateLimitInfo {
	if info := extractOpenAIRateLimitInfo(channel, modelName, headers); info != nil {
		return info
	}
	if info := extractAnthropicRateLimitInfo(channel, modelName, headers); info != nil {
		return info
	}
	return nil
}

func normalizeChannelTestEndpoint(channel *model.Channel, modelName, endpointType string) string {
	normalized := strings.TrimSpace(endpointType)
	if normalized != "" {
		return normalized
	}
	if channel != nil && channel.Type == constant.ChannelTypeAzure {
		info := &relaycommon.RelayInfo{OriginModelName: modelName, ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: channel.Type, UpstreamModelName: playgroundMappedModel(channel, modelName), ChannelOtherSettings: channel.GetOtherSettings(),
		}}
		info.ModelMappingTargetName = info.UpstreamModelName
		modelName = relaycommon.AzureModelName(info, info.UpstreamModelName)
		if strings.Contains(modelName, "embedding") {
			return string(constant.EndpointTypeEmbeddings)
		}
		if strings.HasSuffix(modelName, ratio_setting.CompactModelSuffix) {
			return string(constant.EndpointTypeOpenAIResponseCompact)
		}
		return string(common.GetEndpointTypesByChannelType(channel.Type, modelName)[0])
	}
	if channel != nil && channel.Type == constant.ChannelTypeGemini && constant.IsGeminiDecisionModel(playgroundMappedModel(channel, modelName)) {
		return string(constant.EndpointTypeGeminiDecisions)
	}
	if channel != nil && (channel.Type == constant.ChannelTypeOpenRouter || channel.Type == constant.ChannelTypeVertexAi) {
		endpoints := common.GetEndpointTypesByChannelType(channel.Type, modelName)
		if len(endpoints) > 0 {
			return string(endpoints[0])
		}
	}
	if channel != nil && (channel.Type == constant.ChannelTypeQianwenAI || channel.Type == constant.ChannelTypeTavily) {
		// Select the protocol using the mapped model, while retaining the client
		// alias on the real request and its billing snapshot.
		mappingContext, _ := gin.CreateTestContext(httptest.NewRecorder())
		mappingContext.Set("model_mapping", channel.GetModelMapping())
		mappingInfo := &relaycommon.RelayInfo{OriginModelName: modelName}
		if err := helper.ModelMappedHelper(mappingContext, mappingInfo, nil); err == nil {
			modelName = mappingInfo.UpstreamModelName
		}
		return string(common.GetEndpointTypesByChannelType(channel.Type, modelName)[0])
	}
	if channel != nil && channel.Type == constant.ChannelTypeTypeSafe {
		return string(constant.EndpointTypeTypeSafeSystemOne)
	}
	if channel != nil && channel.Type == constant.ChannelTypeMistral {
		if mistral.IsModerationModel(modelName) {
			return string(constant.EndpointTypeModerations)
		}
		if mistral.IsTranscriptionModel(modelName) {
			return string(constant.EndpointTypeAudioTranscription)
		}
		if strings.Contains(strings.ToLower(modelName), "embed") {
			return string(constant.EndpointTypeEmbeddings)
		}
		return string(constant.EndpointTypeOpenAI)
	}
	if channel != nil && channel.Type == constant.ChannelTypeCohere {
		if common.IsCohereRerankModel(modelName) {
			return string(constant.EndpointTypeCohereRerank)
		}
		if common.IsCohereEmbeddingModel(modelName) {
			return string(constant.EndpointTypeCohereEmbeddings)
		}
		return string(constant.EndpointTypeCohereChat)
	}
	if channel != nil && channel.Type == constant.ChannelTypeVolcEngine {
		if common.IsVolcEngineContentGenerationTaskModel(modelName) {
			return string(constant.EndpointTypeOpenAIVideo)
		}
		if common.IsVolcEngineImageGenerationModel(modelName) {
			return string(constant.EndpointTypeImageGeneration)
		}
		if common.IsVolcEngineEmbeddingModel(modelName) {
			return string(constant.EndpointTypeEmbeddings)
		}
	}
	if channel != nil && channel.Type == constant.ChannelTypeGCP {
		if common.IsGCPSpeechModel(modelName) {
			return string(constant.EndpointTypeAudioSpeech)
		}
		if common.IsGCPTranscriptionModel(modelName) {
			return string(constant.EndpointTypeAudioTranscription)
		}
	}
	if channel != nil && channel.Type == constant.ChannelTypeGMICloud && gmicloud.IsBatchModel(modelName) {
		return string(constant.EndpointTypeBatchGeneration)
	}
	if channel != nil && channel.Type == constant.ChannelTypeGMICloud && gmicloud.IsImageModel(modelName) {
		return string(constant.EndpointTypeImageGeneration)
	}
	if channel != nil && channel.Type == constant.ChannelTypeVyceAI {
		return string(constant.EndpointTypeImageGeneration)
	}
	if channel != nil && channel.Type == constant.ChannelTypeOpenCode {
		switch constant.GetOpenCodeEndpoint(modelName) {
		case constant.OpenCodeEndpointResponses:
			return string(constant.EndpointTypeOpenAIResponse)
		case constant.OpenCodeEndpointMessages:
			return string(constant.EndpointTypeAnthropic)
		case constant.OpenCodeEndpointGemini:
			return string(constant.EndpointTypeGemini)
		default:
			return string(constant.EndpointTypeOpenAI)
		}
	}
	if channel != nil && channel.Type == constant.ChannelTypeOpenCodeGo {
		switch constant.GetOpenCodeGoEndpoint(modelName) {
		case constant.OpenCodeEndpointResponses:
			return string(constant.EndpointTypeOpenAIResponse)
		case constant.OpenCodeEndpointMessages:
			return string(constant.EndpointTypeAnthropic)
		default:
			return string(constant.EndpointTypeOpenAI)
		}
	}
	if (channel == nil || channel.Type != constant.ChannelTypePoe) && common.IsVideoGenerationModel(modelName) {
		return string(constant.EndpointTypeOpenAIVideo)
	}
	if strings.HasSuffix(modelName, ratio_setting.CompactModelSuffix) {
		return string(constant.EndpointTypeOpenAIResponseCompact)
	}
	if channel != nil && channel.Type == constant.ChannelTypeCodex {
		return string(constant.EndpointTypeOpenAIResponse)
	}
	return normalized
}

func testChannel(channel *model.Channel, testModel string, endpointType string, isStream bool) testResult {
	tik := time.Now()
	explicitEndpoint := strings.TrimSpace(endpointType) != ""
	directEndpoint := false
	if explicitEndpoint {
		if _, ok := common.GetDefaultEndpointInfo(constant.EndpointType(strings.TrimSpace(endpointType))); !ok {
			return testResult{localErr: fmt.Errorf("unknown test endpoint: %s", endpointType)}
		}
	}
	var unsupportedTestChannelTypes = []int{
		constant.ChannelTypeMidjourney,
		constant.ChannelTypeMidjourneyPlus,
		constant.ChannelTypeSunoAPI,
		constant.ChannelTypeKling,
		constant.ChannelTypeJimeng,
		constant.ChannelTypeDoubaoVideo,
		constant.ChannelTypeVidu,
	}
	if !explicitEndpoint && lo.Contains(unsupportedTestChannelTypes, channel.Type) {
		channelTypeName := constant.GetChannelTypeName(channel.Type)
		return testResult{
			localErr: fmt.Errorf("%s channel test is not supported", channelTypeName),
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	testModel = strings.TrimSpace(testModel)
	if testModel == "" {
		if channel.TestModel != nil && *channel.TestModel != "" {
			testModel = strings.TrimSpace(*channel.TestModel)
		} else {
			models := channel.GetModels()
			if len(models) > 0 {
				testModel = strings.TrimSpace(models[0])
			}
			if channel.Type == constant.ChannelTypeTavily && (testModel == "" || lo.Contains(models, string(constant.EndpointTypeTavilySearch))) {
				testModel = string(constant.EndpointTypeTavilySearch)
			}
			if testModel == "" {
				testModel = "gpt-4o-mini"
				if channel.Type == constant.ChannelTypeTypeSafe {
					testModel = "jev-latest"
				}
			}
		}
	}

	if explicitEndpoint {
		var err error
		channel, directEndpoint, err = channelForExplicitEndpointTest(channel, constant.EndpointType(strings.TrimSpace(endpointType)), testModel)
		if err != nil {
			return testResult{localErr: err}
		}
	}
	endpointType = normalizeChannelTestEndpoint(channel, testModel, endpointType)
	if !common.ChannelTestEndpointSupportsStream(constant.EndpointType(endpointType)) {
		isStream = false
	}

	requestPath := "/v1/chat/completions"

	// 如果指定了端点类型，使用指定的端点类型
	if endpointType != "" {
		if endpointInfo, ok := common.GetDefaultEndpointInfo(constant.EndpointType(endpointType)); ok {
			requestPath = endpointInfo.Path
		}
	} else {
		// 如果没有指定端点类型，使用原有的自动检测逻辑

		if strings.Contains(strings.ToLower(testModel), "rerank") {
			requestPath = "/v1/rerank"
		}

		// 先判断是否为 Embedding 模型
		if strings.Contains(strings.ToLower(testModel), "embedding") ||
			strings.HasPrefix(testModel, "m3e") || // m3e 系列模型
			strings.Contains(testModel, "bge-") || // bge 系列模型
			strings.Contains(testModel, "embed") ||
			channel.Type == constant.ChannelTypeMokaAI { // 其他 embedding 模型
			requestPath = "/v1/embeddings" // 修改请求路径
		}

		if (channel.Type != constant.ChannelTypePoe && common.IsImageGenerationModel(testModel)) ||
			(channel.Type == constant.ChannelTypeVolcEngine && common.IsVolcEngineImageGenerationModel(testModel)) {
			requestPath = "/v1/images/generations"
		}

		if (channel.Type != constant.ChannelTypePoe && common.IsVideoGenerationModel(testModel)) ||
			(channel.Type == constant.ChannelTypeVolcEngine && common.IsVolcEngineContentGenerationTaskModel(testModel)) {
			requestPath = "/v1/videos"
		}

		// responses-only models
		if strings.Contains(strings.ToLower(testModel), "codex") {
			requestPath = "/v1/responses"
		}

		// responses compaction models (must use /v1/responses/compact)
		if strings.HasSuffix(testModel, ratio_setting.CompactModelSuffix) {
			requestPath = "/v1/responses/compact"
		}
	}
	if strings.HasPrefix(requestPath, "/v1/responses/compact") {
		testModel = ratio_setting.WithCompactModelSuffix(testModel)
	}

	if endpointType == string(constant.EndpointTypeVertexNative) {
		cap, err := vertexmodel.Resolve(testModel)
		if err != nil {
			return testResult{localErr: err}
		}
		requestPath = "/v1/models/" + testModel + ":" + cap.Action
	}
	c.Request = &http.Request{
		Method: "POST",
		URL:    &url.URL{Path: requestPath}, // 使用动态路径
		Body:   nil,
		Header: make(http.Header),
	}

	cache, err := model.GetUserCache(1)
	if err != nil {
		return testResult{
			localErr:    err,
			newAPIError: nil,
		}
	}
	cache.WriteContext(c)
	c.Set("id", 1)

	//c.Request.Header.Set("Authorization", "Bearer "+channel.Key)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("channel", channel.Type)
	c.Set("base_url", channel.GetBaseURL())
	group, _ := model.GetUserGroup(1, false)
	c.Set("group", group)

	newAPIError := middleware.SetupContextForSelectedChannel(c, channel, testModel)
	if newAPIError != nil {
		return testResult{
			context:     c,
			localErr:    newAPIError,
			newAPIError: newAPIError,
		}
	}

	// Determine relay format based on endpoint type or request path
	var relayFormat types.RelayFormat
	// 根据指定的端点类型设置 relayFormat
	if endpointType != "" {
		switch constant.EndpointType(endpointType) {
		case constant.EndpointTypeTavilySearch, constant.EndpointTypeTavilyExtract, constant.EndpointTypeTavilyMap, constant.EndpointTypeTavilyCrawl:
			relayFormat = types.RelayFormatTavily
		case constant.EndpointTypeTypeSafeSystemOne:
			relayFormat = types.RelayFormatTypeSafe
		case constant.EndpointTypeOpenAI, constant.EndpointTypeCohereChat:
			relayFormat = types.RelayFormatOpenAI
		case constant.EndpointTypeOpenAIResponse:
			relayFormat = types.RelayFormatOpenAIResponses
		case constant.EndpointTypeOpenAIDecisions:
			relayFormat = types.RelayFormatOpenAIDecisions
		case constant.EndpointTypeGeminiDecisions:
			relayFormat = types.RelayFormatGeminiDecisions
		case constant.EndpointTypeOpenAIResponseCompact:
			relayFormat = types.RelayFormatOpenAIResponsesCompaction
		case constant.EndpointTypeAnthropic:
			relayFormat = types.RelayFormatClaude
		case constant.EndpointTypeGemini, constant.EndpointTypeVertexNative:
			relayFormat = types.RelayFormatGemini
		case constant.EndpointTypeJinaRerank, constant.EndpointTypeCohereRerank:
			relayFormat = types.RelayFormatRerank
		case constant.EndpointTypeImageGeneration:
			relayFormat = types.RelayFormatOpenAIImage
		case constant.EndpointTypeEmbeddings, constant.EndpointTypeCohereEmbeddings:
			relayFormat = types.RelayFormatEmbedding
		case constant.EndpointTypeOpenAIVideo, constant.EndpointTypeBatchGeneration:
			relayFormat = types.RelayFormatTask
		case constant.EndpointTypeAudioSpeech, constant.EndpointTypeAudioTranscription:
			relayFormat = types.RelayFormatOpenAIAudio
		default:
			relayFormat = types.RelayFormatOpenAI
		}
	} else {
		// 根据请求路径自动检测
		relayFormat = types.RelayFormatOpenAI
		if c.Request.URL.Path == "/v1/embeddings" {
			relayFormat = types.RelayFormatEmbedding
		}
		if c.Request.URL.Path == "/v1/images/generations" {
			relayFormat = types.RelayFormatOpenAIImage
		}
		if c.Request.URL.Path == "/v1/messages" {
			relayFormat = types.RelayFormatClaude
		}
		if strings.Contains(c.Request.URL.Path, "/v1beta/models") {
			relayFormat = types.RelayFormatGemini
		}
		if c.Request.URL.Path == "/v1/rerank" || c.Request.URL.Path == "/rerank" {
			relayFormat = types.RelayFormatRerank
		}
		if c.Request.URL.Path == "/v1/responses" {
			relayFormat = types.RelayFormatOpenAIResponses
		}
		if strings.HasPrefix(c.Request.URL.Path, "/v1/responses/compact") {
			relayFormat = types.RelayFormatOpenAIResponsesCompaction
		}
		if c.Request.URL.Path == "/v1/videos" {
			relayFormat = types.RelayFormatTask
		}
	}

	if constant.EndpointType(endpointType) == constant.EndpointTypeOpenAIVideo ||
		constant.EndpointType(endpointType) == constant.EndpointTypeBatchGeneration ||
		(channel.Type == constant.ChannelTypeGMICloud && gmicloud.IsImageModel(testModel)) {
		return testTaskChannel(c, channel, testModel, tik, directEndpoint)
	}

	request := buildTestRequest(testModel, endpointType, channel, isStream)

	info, err := relaycommon.GenRelayInfo(c, relayFormat, request, nil)

	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeGenRelayInfoFailed),
		}
	}

	info.IsChannelTest = true
	info.InitChannelMeta(c)

	err = attachTestBillingRequestInput(info, request)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed),
		}
	}

	var namedPassThroughBody []byte
	if (relaycommon.IsNamedDecisionsRequest(request) && relaycommon.NamedDecisionsPassThrough(info)) || relaycommon.GeminiDecisionsPassThrough(info) {
		namedPassThroughBody, err = common.Marshal(request)
		if err != nil {
			return testResult{context: c, localErr: err, newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed)}
		}
	}
	err = helper.ModelMappedHelper(c, info, request)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeChannelModelMappedError),
		}
	}

	testModel = info.UpstreamModelName
	// 更新请求中的模型名称
	request.SetModelName(testModel)
	if channel.Type == constant.ChannelTypeBilibiliWeb && constant.IsBilibiliWebEchoModel(testModel) {
		echoRequest := bilibili_web.EchoTestRequest(testModel)
		request = echoRequest
		info.Request = request
		info.IsStream = false
		isStream = false
		if endpointType == string(constant.EndpointTypeOpenAIResponse) {
			return testResult{context: c, localErr: fmt.Errorf("Echo only supports audio Chat Completions")}
		}
		billingRequest := *echoRequest
		billingRequest.Model = info.OriginModelName
		if err := attachTestBillingRequestInput(info, &billingRequest); err != nil {
			return testResult{context: c, localErr: err, newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed)}
		}
	}
	if channel.Type == constant.ChannelTypeQianwenAI && constant.IsQianwenIntentModel(testModel) {
		if chat, ok := request.(*dto.GeneralOpenAIRequest); ok && info.RelayMode == relayconstant.RelayModeChatCompletions {
			// Apply after mapping so aliases get the same intent classification test.
			chat.Messages = []dto.Message{
				{Role: "system", Content: "You are Qwen, created by Alibaba Cloud. You are a helpful assistant.\nYou should choose one tag from the tag list:\n{\"greeting\":\"问候\",\"weather\":\"查询天气\"}\nJust reply with the chosen tag."},
				{Role: "user", Content: "你好"},
			}
			// Keep billing inspection aligned with this sample and the client alias.
			billingRequest := *chat
			billingRequest.Model = info.OriginModelName
			if err := attachTestBillingRequestInput(info, &billingRequest); err != nil {
				return testResult{context: c, localErr: err, newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed)}
			}
		}
	}

	apiType, _ := common.ChannelType2APIType(channel.Type)
	adaptor := relay.GetAdaptor(apiType)
	if adaptor == nil {
		return testResult{
			context:     c,
			localErr:    fmt.Errorf("invalid api type: %d, adaptor is nil", apiType),
			newAPIError: types.NewError(fmt.Errorf("invalid api type: %d, adaptor is nil", apiType), types.ErrorCodeInvalidApiType),
		}
	}
	if directEndpoint {
		adaptor = &explicitEndpointTestAdaptor{Adaptor: adaptor, endpoint: constant.EndpointType(endpointType)}
	}

	//// 创建一个用于日志的 info 副本，移除 ApiKey
	//logInfo := info
	//logInfo.ApiKey = ""
	common.SysLog(fmt.Sprintf("testing channel %d with model %s , info %+v ", channel.Id, testModel, info.ToString()))

	priceData, err := helper.ModelPriceHelper(c, info, 0, request.GetTokenCountMeta())
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest)),
		}
	}

	adaptor.Init(info)

	var convertedRequest any
	var convertedAudioReader io.Reader
	// 根据 RelayMode 选择正确的转换函数
	switch info.RelayMode {
	case relayconstant.RelayModeDecisions:
		convertedRequest = request
	case relayconstant.RelayModeTavily, relayconstant.RelayModeTypeSafeSystemOne:
		convertedRequest = request
	case relayconstant.RelayModeAudioSpeech, relayconstant.RelayModeAudioTranscription, relayconstant.RelayModeAudioTranslation:
		if audioReq, ok := request.(*dto.AudioRequest); ok {
			if (channel.Type == constant.ChannelTypeMistral || channel.Type == constant.ChannelTypeOpenAI || channel.Type == constant.ChannelTypeOpenRouter || channel.Type == constant.ChannelTypeVertexAi) && info.RelayMode == relayconstant.RelayModeAudioTranscription {
				if err = prepareTranscriptionTest(c, audioReq.Model); err != nil {
					return testResult{context: c, localErr: err, newAPIError: types.NewError(err, types.ErrorCodeConvertRequestFailed)}
				}
			}
			convertedAudioReader, err = adaptor.ConvertAudioRequest(c, info, *audioReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid audio request type"),
				newAPIError: types.NewError(errors.New("invalid audio request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeEmbeddings:
		// Embedding 请求 - request 已经是正确的类型
		if embeddingReq, ok := request.(*dto.EmbeddingRequest); ok {
			convertedRequest, err = adaptor.ConvertEmbeddingRequest(c, info, *embeddingReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid embedding request type"),
				newAPIError: types.NewError(errors.New("invalid embedding request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeImagesGenerations:
		// 图像生成请求 - request 已经是正确的类型
		if imageReq, ok := request.(*dto.ImageRequest); ok {
			convertedRequest, err = adaptor.ConvertImageRequest(c, info, *imageReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid image request type"),
				newAPIError: types.NewError(errors.New("invalid image request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeRerank:
		// Rerank 请求 - request 已经是正确的类型
		if rerankReq, ok := request.(*dto.RerankRequest); ok {
			convertedRequest, err = adaptor.ConvertRerankRequest(c, info.RelayMode, *rerankReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid rerank request type"),
				newAPIError: types.NewError(errors.New("invalid rerank request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeResponses:
		// Response 请求 - request 已经是正确的类型
		if responseReq, ok := request.(*dto.OpenAIResponsesRequest); ok {
			convertedRequest, err = adaptor.ConvertOpenAIResponsesRequest(c, info, *responseReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid response request type"),
				newAPIError: types.NewError(errors.New("invalid response request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeResponsesCompact:
		// Response compaction request - convert to OpenAIResponsesRequest before adapting
		switch req := request.(type) {
		case *dto.OpenAIResponsesCompactionRequest:
			convertedRequest, err = adaptor.ConvertOpenAIResponsesRequest(c, info, dto.OpenAIResponsesRequest{
				Model:              req.Model,
				Input:              req.Input,
				Instructions:       req.Instructions,
				PreviousResponseID: req.PreviousResponseID,
			})
		case *dto.OpenAIResponsesRequest:
			convertedRequest, err = adaptor.ConvertOpenAIResponsesRequest(c, info, *req)
		default:
			return testResult{
				context:     c,
				localErr:    errors.New("invalid response compaction request type"),
				newAPIError: types.NewError(errors.New("invalid response compaction request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	default:
		if native, ok := request.(*dto.VertexRequest); ok {
			if directEndpoint {
				convertedRequest = native
				break
			}
			a, ok := adaptor.(*vertexchannel.Adaptor)
			if !ok {
				return testResult{localErr: errors.New("Vertex native tests require a Vertex channel")}
			}
			if a.RequiresCallPrice() && !info.PriceData.UsePrice {
				return testResult{localErr: errors.New("configure per-request pricing for this Vertex model")}
			}
			convertedAudioReader, err = a.ConvertNativeRequest(c, info, native)
			break
		}
		// Chat/Completion 等其他请求类型
		if claudeReq, ok := request.(*dto.ClaudeRequest); ok && channel.Type == constant.ChannelTypeXunfeiMaas {
			convertedRequest, err = adaptor.ConvertClaudeRequest(c, info, claudeReq)
		} else if generalReq, ok := request.(*dto.GeneralOpenAIRequest); ok {
			convertedRequest, err = adaptor.ConvertOpenAIRequest(c, info, generalReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid general request type"),
				newAPIError: types.NewError(errors.New("invalid general request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	}

	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeConvertRequestFailed),
		}
	}
	var jsonData []byte
	if convertedAudioReader != nil {
		jsonData, err = io.ReadAll(convertedAudioReader)
		if err != nil {
			return testResult{
				context:     c,
				localErr:    err,
				newAPIError: types.NewError(err, types.ErrorCodeReadRequestBodyFailed),
			}
		}
	} else {
		jsonData, err = common.Marshal(convertedRequest)
		if err != nil {
			return testResult{
				context:     c,
				localErr:    err,
				newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed),
			}
		}
	}

	//jsonData, err = relaycommon.RemoveDisabledFields(jsonData, info.ChannelOtherSettings)
	//if err != nil {
	//	return testResult{
	//		context:     c,
	//		localErr:    err,
	//		newAPIError: types.NewError(err, types.ErrorCodeConvertRequestFailed),
	//	}
	//}

	isMultipart := strings.HasPrefix(c.GetHeader("Content-Type"), "multipart/form-data")
	if len(info.ParamOverride) > 0 && !isMultipart && !relayconstant.IsDecisionsMode(info.RelayMode) {
		jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
		if err != nil {
			if fixedErr, ok := relaycommon.AsParamOverrideReturnError(err); ok {
				return testResult{
					context:     c,
					localErr:    fixedErr,
					newAPIError: relaycommon.NewAPIErrorFromParamOverride(fixedErr),
				}
			}
			return testResult{
				context:     c,
				localErr:    err,
				newAPIError: types.NewError(err, types.ErrorCodeChannelParamOverrideInvalid),
			}
		}
	}
	if channel.Type == constant.ChannelTypeOpenAI || relayconstant.IsDecisionsMode(info.RelayMode) {
		if relayconstant.IsDecisionsMode(info.RelayMode) {
			if namedPassThroughBody != nil {
				jsonData = namedPassThroughBody
				info.MarkModelMappingBypassed()
			}
			jsonData, err = relaycommon.PrepareDecisionsRequest(info, jsonData)
		} else if explicitEndpoint && info.RelayMode == relayconstant.RelayModeChatCompletions {
			// An explicit endpoint must not be silently changed to /responses.
			jsonData, info.UpstreamModelName, _, err = relaycommon.NormalizeOpenAIRequest(jsonData, false)
		} else {
			jsonData, err = prepareOpenAIChannelTestRequest(info, jsonData)
		}
		if err != nil {
			return testResult{context: c, localErr: err, newAPIError: types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())}
		}
	}
	if channel.Type == constant.ChannelTypeTavily {
		op := constant.EndpointType(info.UpstreamModelName)
		if directEndpoint {
			op = constant.EndpointType(endpointType)
		}
		jsonData, _, err = tavily.Prepare(op, jsonData)
		if err != nil {
			return testResult{context: c, localErr: err}
		}
		if !priceData.UsePrice {
			return testResult{context: c, localErr: errors.New("configure a Tavily price per credit")}
		}
	}
	if channel.Type == constant.ChannelTypeAzure && !isMultipart {
		jsonData, err = prepareAzureChannelTestRequest(info, jsonData)
		if err != nil {
			return testResult{context: c, localErr: err, newAPIError: types.NewError(err, types.ErrorCodeConvertRequestFailed)}
		}
	}
	// Check the final body: channel overrides must not enable streaming for
	// synchronous test samples. Multipart samples never apply JSON overrides.
	if !isMultipart && !common.ChannelTestEndpointSupportsStream(constant.EndpointType(endpointType)) &&
		(gjson.GetBytes(jsonData, "stream").Bool() || gjson.GetBytes(jsonData, "stream_format").String() == "sse") {
		err := fmt.Errorf("%s channel tests do not support streaming", endpointType)
		return testResult{context: c, localErr: err, newAPIError: types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())}
	}

	reservation, reserveErr := reserveChannelDailySuccess(channel)
	if reserveErr != nil {
		return testResult{
			context:     c,
			localErr:    reserveErr.Err,
			newAPIError: reserveErr,
		}
	}
	testSucceeded := false
	defer func() {
		if !testSucceeded {
			model.ReleaseChannelDailySuccess(reservation)
		}
	}()

	requestBody := bytes.NewBuffer(jsonData)
	c.Request.Body = io.NopCloser(bytes.NewBuffer(jsonData))
	resp, err := adaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError),
		}
	}
	var httpResp *http.Response
	var rateLimit *channelRateLimitInfo
	if resp != nil {
		httpResp = resp.(*http.Response)
		rateLimit = extractChannelRateLimitInfo(channel, info.UpstreamModelName, httpResp.Header)
		if httpResp.StatusCode != http.StatusOK {
			err := service.RelayErrorHandler(c.Request.Context(), httpResp, true)
			common.SysError(fmt.Sprintf(
				"channel test bad response: channel_id=%d name=%s type=%d model=%s endpoint_type=%s status=%d err=%v",
				channel.Id,
				channel.Name,
				channel.Type,
				testModel,
				endpointType,
				httpResp.StatusCode,
				err,
			))
			return testResult{
				context:     c,
				localErr:    err,
				newAPIError: types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError),
				rateLimit:   rateLimit,
			}
		}
	}
	responseCapture := captureTestUpstreamResponse(info, httpResp)
	usageA, respErr := adaptor.DoResponse(c, httpResp, info)
	if finishErr := relaycommon.FinalizeRelayResponse(c); finishErr != nil && respErr == nil {
		respErr = types.NewError(finishErr, types.ErrorCodeBadResponseBody, types.ErrOptionWithSkipRetry())
	}
	if respErr != nil {
		return testResult{
			context:     c,
			localErr:    respErr,
			newAPIError: respErr,
			rateLimit:   rateLimit,
		}
	}
	usage, usageErr := coerceTestUsage(usageA, isStream, info.GetEstimatePromptTokens())
	if usageErr != nil {
		return testResult{
			context:     c,
			localErr:    usageErr,
			newAPIError: types.NewOpenAIError(usageErr, types.ErrorCodeBadResponseBody, http.StatusInternalServerError),
			rateLimit:   rateLimit,
		}
	}
	result := w.Result()
	respBody, err := readTestResponseBody(result.Body, isStream)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError),
			rateLimit:   rateLimit,
		}
	}
	if bodyErr := validateTestResponseBody(respBody, isStream); bodyErr != nil {
		return testResult{
			context:     c,
			localErr:    bodyErr,
			newAPIError: types.NewOpenAIError(bodyErr, types.ErrorCodeBadResponseBody, http.StatusInternalServerError),
			rateLimit:   rateLimit,
		}
	}
	info.SetEstimatePromptTokens(usage.PromptTokens)

	quota, tieredResult := settleTestQuota(info, priceData, usage)
	tok := time.Now()
	milliseconds := tok.Sub(tik).Milliseconds()
	consumedTime := float64(milliseconds) / 1000.0
	other := buildTestLogOther(c, info, priceData, usage, tieredResult)
	model.RecordConsumeLog(c, 1, model.RecordConsumeLogParams{
		ChannelId:        channel.Id,
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		ModelName:        info.GetDisplayModelName(),
		TokenName:        "模型测试",
		Quota:            quota,
		Content:          "模型测试",
		UseTimeSeconds:   int(consumedTime),
		IsStream:         info.IsStream,
		Group:            info.UsingGroup,
		Other:            other,
	})
	var responseSummary *channelTestResponseSummary
	if info.RelayMode == relayconstant.RelayModeAudioSpeech {
		responseSummary = &channelTestResponseSummary{ContentType: result.Header.Get("Content-Type"), Bytes: len(respBody)}
		common.SysLog(fmt.Sprintf("testing channel #%d, audio response: %s, %d bytes", channel.Id, responseSummary.ContentType, responseSummary.Bytes))
	} else {
		common.SysLog(fmt.Sprintf("testing channel #%d, response: \n%s", channel.Id, string(respBody)))
	}
	upstreamModel := extractTestUpstreamModel(responseCapture.Snapshot().UpstreamResponseBody)
	if upstreamModel == "" && (info.RelayMode == relayconstant.RelayModeAudioSpeech || channel.Type == constant.ChannelTypeTavily) {
		upstreamModel = info.UpstreamModelName
	}
	testSucceeded = true
	return testResult{
		context:         c,
		localErr:        nil,
		newAPIError:     nil,
		rateLimit:       rateLimit,
		upstreamModel:   upstreamModel,
		usage:           usage,
		responseSummary: responseSummary,
	}
}

func buildTestVideoRequestBody(modelName string) ([]byte, error) {
	body := map[string]any{
		"model":  modelName,
		"prompt": "A short cinematic video of a cat walking through a garden.",
	}

	lowerModel := strings.ToLower(strings.TrimSpace(modelName))
	if common.IsVolcEngine3DGenerationModel(modelName) {
		body["prompt"] = "Create a simple 3D model from the reference image."
		body["image_url"] = "https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg"
	} else if strings.Contains(lowerModel, "i2v") {
		body["image_url"] = "https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg"
	} else if strings.Contains(lowerModel, "flf2v") {
		body["images"] = []string{
			"https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg",
			"https://upload.wikimedia.org/wikipedia/commons/thumb/a/a9/Example.jpg/320px-Example.jpg",
		}
	}
	switch {
	case strings.HasPrefix(lowerModel, "sora-"):
		body["seconds"] = "4"
		body["size"] = "720x1280"
	case strings.HasPrefix(lowerModel, "veo-"):
		body["duration"] = 8
		body["size"] = "1280x720"
	}

	return common.Marshal(body)
}

func taskErrorToTestResult(c *gin.Context, taskErr *dto.TaskError) testResult {
	if taskErr == nil {
		return testResult{context: c}
	}
	message := taskErr.Message
	if message == "" && taskErr.Error != nil {
		message = taskErr.Error.Error()
	}
	if message == "" {
		message = taskErr.Code
	}
	if message == "" {
		message = "task request failed"
	}
	return testResult{
		context:     c,
		localErr:    errors.New(message),
		newAPIError: service.TaskErrorToAPIError(taskErr),
	}
}

func applyTaskTestOtherRatios(info *relaycommon.RelayInfo, ratios map[string]float64) {
	if info == nil || len(ratios) == 0 {
		return
	}
	for key, ratio := range ratios {
		info.PriceData.AddOtherRatio(key, ratio)
	}
	if common.StringsContains(constant.TaskPricePatches, info.OriginModelName) {
		return
	}
	for _, ratio := range info.PriceData.OtherRatios {
		if ratio != 1.0 {
			info.PriceData.Quota = int(float64(info.PriceData.Quota) * ratio)
		}
	}
}

func buildTaskTestLogOther(info *relaycommon.RelayInfo, taskID, requestPath string) map[string]interface{} {
	other := map[string]interface{}{
		"is_task":      true,
		"request_path": requestPath,
		"task_id":      taskID,
		"model_price":  info.PriceData.ModelPrice,
	}
	if info.PriceData.ModelRatio > 0 {
		other["model_ratio"] = info.PriceData.ModelRatio
	}
	other["group_ratio"] = info.PriceData.GroupRatioInfo.GroupRatio
	if info.PriceData.GroupRatioInfo.HasSpecialRatio {
		other["user_group_ratio"] = info.PriceData.GroupRatioInfo.GroupSpecialRatio
	}
	for key, ratio := range info.PriceData.OtherRatios {
		other[key] = ratio
	}
	if info.ShouldExposeModelMapping() {
		other["is_model_mapped"] = true
		other["upstream_model_name"] = info.UpstreamModelName
	}
	return other
}

func testTaskChannel(c *gin.Context, channel *model.Channel, testModel string, tik time.Time, directEndpoint bool) testResult {
	taskEndpointType := constant.EndpointTypeOpenAIVideo
	var jsonData []byte
	var err error
	if channel.Type == constant.ChannelTypeGMICloud && gmicloud.IsImageModel(testModel) {
		taskEndpointType = constant.EndpointTypeImageGeneration
		c.Request.URL.Path = "/v1/images/tasks"
		jsonData, err = common.Marshal(map[string]any{
			"model":   testModel,
			"payload": map[string]any{"prompt": "A small red apple on a white background", "size": "1920x1080"},
		})
	} else if c.Request.URL.Path == "/v1/batch/generations" {
		taskEndpointType = constant.EndpointTypeBatchGeneration
		jsonData, err = common.Marshal(map[string]any{
			"model": testModel,
			"payload": map[string]any{
				"model":      "gemini-3-flash-preview",
				"input_data": `{"request":{"contents":[{"role":"user","parts":[{"text":"Reply only with the number 4."}]}]}}`,
			},
		})
	} else {
		jsonData, err = buildTestVideoRequestBody(testModel)
	}
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed),
		}
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(jsonData))
	c.Request.ContentLength = int64(len(jsonData))

	info, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeGenRelayInfoFailed),
		}
	}
	info.IsChannelTest = true
	info.InitChannelMeta(c)
	if info.TaskRelayInfo == nil {
		info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
	}
	if info.PublicTaskID == "" {
		info.PublicTaskID = model.GenerateTaskID()
	}

	platform := relay.GetTaskPlatform(c)
	adaptor := relay.GetTaskAdaptor(platform)
	if adaptor == nil {
		err := fmt.Errorf("invalid api platform: %s", platform)
		taskErr := service.TaskErrorWrapperLocal(err, "invalid_api_platform", http.StatusBadRequest)
		return taskErrorToTestResult(c, taskErr)
	}
	if directEndpoint {
		adaptor = &explicitEndpointTaskTestAdaptor{TaskAdaptor: adaptor, endpoint: taskEndpointType, body: jsonData}
	}
	adaptor.Init(info)
	if taskErr := adaptor.ValidateRequestAndSetAction(c, info); taskErr != nil {
		return taskErrorToTestResult(c, taskErr)
	}

	modelName := info.OriginModelName
	if modelName == "" {
		modelName = service.CoverTaskActionToModelName(platform, info.Action)
	}
	info.OriginModelName = modelName
	info.UpstreamModelName = modelName
	if err := helper.ModelMappedHelper(c, info, nil); err != nil {
		taskErr := service.TaskErrorWrapperLocal(err, "model_mapping_failed", http.StatusBadRequest)
		return taskErrorToTestResult(c, taskErr)
	}

	priceData, err := helper.ModelPriceHelperPerCall(c, info)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest)),
		}
	}
	info.PriceData = priceData
	applyTaskTestOtherRatios(info, adaptor.EstimateBilling(c, info))

	requestBody, err := adaptor.BuildRequestBody(c, info)
	if err != nil {
		taskErr := service.TaskErrorWrapper(err, "build_request_failed", http.StatusInternalServerError)
		return taskErrorToTestResult(c, taskErr)
	}

	reservation, reserveErr := reserveChannelDailySuccess(channel)
	if reserveErr != nil {
		return testResult{
			context:     c,
			localErr:    reserveErr.Err,
			newAPIError: reserveErr,
		}
	}
	testSucceeded := false
	defer func() {
		if !testSucceeded {
			model.ReleaseChannelDailySuccess(reservation)
		}
	}()

	resp, err := adaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError),
		}
	}
	if resp == nil {
		err := errors.New("empty upstream response")
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError),
		}
	}
	rateLimit := extractChannelRateLimitInfo(channel, info.UpstreamModelName, resp.Header)
	accepted := resp.StatusCode == http.StatusOK ||
		((directEndpoint || channel.Type == constant.ChannelTypeOpenRouter) && resp.StatusCode == http.StatusAccepted) ||
		(directEndpoint && resp.StatusCode == http.StatusCreated)
	if !accepted {
		err := service.RelayErrorHandler(c.Request.Context(), resp, false)
		common.SysError(fmt.Sprintf(
			"channel test bad response: channel_id=%d name=%s type=%d model=%s endpoint_type=%s status=%d err=%v",
			channel.Id,
			channel.Name,
			channel.Type,
			testModel,
			taskEndpointType,
			resp.StatusCode,
			err,
		))
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError),
			rateLimit:   rateLimit,
		}
	}

	responseCapture := captureTestUpstreamResponse(info, resp)
	taskID, _, taskErr := adaptor.DoResponse(c, resp, info)
	if taskErr != nil {
		result := taskErrorToTestResult(c, taskErr)
		result.rateLimit = rateLimit
		return result
	}

	tok := time.Now()
	milliseconds := tok.Sub(tik).Milliseconds()
	consumedTime := float64(milliseconds) / 1000.0
	userID := info.UserId
	if userID == 0 {
		userID = 1
	}
	model.RecordConsumeLog(c, userID, model.RecordConsumeLogParams{
		ChannelId:      channel.Id,
		ModelName:      info.GetDisplayModelName(),
		TokenName:      "模型测试",
		Quota:          info.PriceData.Quota,
		Content:        "模型测试",
		TokenId:        info.TokenId,
		UseTimeSeconds: int(consumedTime),
		IsStream:       false,
		Group:          info.UsingGroup,
		Other:          buildTaskTestLogOther(info, taskID, c.Request.URL.Path),
	})
	common.SysLog(fmt.Sprintf("testing channel #%d, task id: %s", channel.Id, taskID))
	testSucceeded = true
	return testResult{
		context:       c,
		localErr:      nil,
		newAPIError:   nil,
		rateLimit:     rateLimit,
		upstreamModel: extractTestUpstreamModel(responseCapture.Snapshot().UpstreamResponseBody),
	}
}

func attachTestBillingRequestInput(info *relaycommon.RelayInfo, request dto.Request) error {
	if info == nil {
		return nil
	}

	input, err := helper.BuildBillingExprRequestInputFromRequest(request, info.RequestHeaders)
	if err != nil {
		return err
	}
	info.BillingRequestInput = &input
	return nil
}

func settleTestQuota(info *relaycommon.RelayInfo, priceData types.PriceData, usage *dto.Usage) (int, *billingexpr.TieredResult) {
	if info != nil && info.ChannelMeta != nil && info.ChannelType == constant.ChannelTypeTavily {
		return info.PriceData.Quota, nil
	}
	if usage != nil && info != nil && info.TieredBillingSnapshot != nil {
		isClaudeUsageSemantic := usage.UsageSemantic == "anthropic" || info.GetFinalRequestRelayFormat() == types.RelayFormatClaude
		usedVars := billingexpr.UsedVars(info.TieredBillingSnapshot.ExprString)
		if ok, quota, result := service.TryTieredSettle(info, service.BuildTieredTokenParams(usage, isClaudeUsageSemantic, usedVars)); ok {
			return quota, result
		}
	}

	quota := 0
	if !priceData.UsePrice {
		quota = usage.PromptTokens + int(math.Round(float64(usage.CompletionTokens)*priceData.CompletionRatio))
		quota = int(math.Round(float64(quota) * priceData.ModelRatio))
		if priceData.ModelRatio != 0 && quota <= 0 {
			quota = 1
		}
		return quota, nil
	}

	return int(priceData.ModelPrice * common.QuotaPerUnit), nil
}

func buildTestLogOther(c *gin.Context, info *relaycommon.RelayInfo, priceData types.PriceData, usage *dto.Usage, tieredResult *billingexpr.TieredResult) map[string]interface{} {
	other := service.GenerateTextOtherInfo(c, info, priceData.ModelRatio, priceData.GroupRatioInfo.GroupRatio, priceData.CompletionRatio,
		usage.PromptTokensDetails.CachedTokens, priceData.CacheRatio, priceData.ModelPrice, priceData.GroupRatioInfo.GroupSpecialRatio)
	if info.ChannelMeta != nil && info.ChannelType == constant.ChannelTypeTavily {
		other["tavily_credits"] = info.TavilyCredits
	}
	if tieredResult != nil {
		service.InjectTieredBillingInfo(other, info, tieredResult)
	}
	return other
}

func coerceTestUsage(usageAny any, isStream bool, estimatePromptTokens int) (*dto.Usage, error) {
	switch u := usageAny.(type) {
	case *dto.Usage:
		return u, nil
	case dto.Usage:
		return &u, nil
	case nil:
		if !isStream {
			return nil, errors.New("usage is nil")
		}
		usage := &dto.Usage{
			PromptTokens: estimatePromptTokens,
		}
		usage.TotalTokens = usage.PromptTokens
		return usage, nil
	default:
		if !isStream {
			return nil, fmt.Errorf("invalid usage type: %T", usageAny)
		}
		usage := &dto.Usage{
			PromptTokens: estimatePromptTokens,
		}
		usage.TotalTokens = usage.PromptTokens
		return usage, nil
	}
}

func readTestResponseBody(body io.ReadCloser, isStream bool) ([]byte, error) {
	defer func() { _ = body.Close() }()
	const maxStreamLogBytes = 8 << 10
	if isStream {
		return io.ReadAll(io.LimitReader(body, maxStreamLogBytes))
	}
	return io.ReadAll(body)
}

func detectErrorFromTestResponseBody(respBody []byte) error {
	b := bytes.TrimSpace(respBody)
	if len(b) == 0 {
		return nil
	}
	if message := detectErrorMessageFromJSONBytes(b); message != "" {
		return fmt.Errorf("upstream error: %s", message)
	}

	for _, line := range bytes.Split(b, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			continue
		}
		if message := detectErrorMessageFromJSONBytes(payload); message != "" {
			return fmt.Errorf("upstream error: %s", message)
		}
	}

	return nil
}

func validateStreamTestResponseBody(respBody []byte) error {
	b := bytes.TrimSpace(respBody)
	if len(b) == 0 {
		return errors.New("stream response body is empty")
	}

	for _, line := range bytes.Split(b, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			continue
		}

		return nil
	}

	return errors.New("stream response body does not contain a valid stream event")
}

func validateTestResponseBody(respBody []byte, isStream bool) error {
	if bodyErr := detectErrorFromTestResponseBody(respBody); bodyErr != nil {
		return bodyErr
	}
	if isStream {
		return validateStreamTestResponseBody(respBody)
	}
	return nil
}

func shouldUseStreamForAutomaticChannelTest(channel *model.Channel) bool {
	return channel != nil && channel.Type == constant.ChannelTypeCodex
}

func detectErrorMessageFromJSONBytes(jsonBytes []byte) string {
	if len(jsonBytes) == 0 {
		return ""
	}
	if jsonBytes[0] != '{' && jsonBytes[0] != '[' {
		return ""
	}
	errVal := gjson.GetBytes(jsonBytes, "error")
	if !errVal.Exists() || errVal.Type == gjson.Null {
		return ""
	}

	message := gjson.GetBytes(jsonBytes, "error.message").String()
	if message == "" {
		message = gjson.GetBytes(jsonBytes, "error.error.message").String()
	}
	if message == "" && errVal.Type == gjson.String {
		message = errVal.String()
	}
	if message == "" {
		message = errVal.Raw
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return "upstream returned error payload"
	}
	return message
}

func buildTestRequest(model string, endpointType string, channel *model.Channel, isStream bool) dto.Request {
	if channel != nil && channel.Type == constant.ChannelTypeTavily {
		endpoint := constant.EndpointType(endpointType)
		if endpoint == constant.EndpointTypeOpenAI || endpoint == "" {
			endpoint = constant.EndpointType(playgroundMappedModel(channel, model))
		}
		return tavily.TestRequest(model, endpoint, endpointType == string(constant.EndpointTypeOpenAI), isStream)
	}
	if channel != nil && channel.Type == constant.ChannelTypeBilibiliWeb && constant.IsBilibiliWebEchoModel(model) {
		return bilibili_web.EchoTestRequest(model)
	}
	if channel != nil && (channel.Type == constant.ChannelTypeBilibili || channel.Type == constant.ChannelTypeBilibiliWeb) {
		switch constant.EndpointType(endpointType) {
		case constant.EndpointTypeOpenAIResponse:
			input, _ := common.Marshal(bilibili.TestPrompt)
			return &dto.OpenAIResponsesRequest{
				Model: model, Input: input, Stream: lo.ToPtr(isStream), MaxOutputTokens: lo.ToPtr(uint(32)),
			}
		case "", constant.EndpointTypeOpenAI:
			request := &dto.GeneralOpenAIRequest{
				Model: model, Messages: []dto.Message{{Role: "user", Content: bilibili.TestPrompt}},
				Stream: lo.ToPtr(isStream), MaxTokens: lo.ToPtr(uint(32)),
			}
			if isStream {
				request.StreamOptions = &dto.StreamOptions{IncludeUsage: lo.ToPtr(true)}
			}
			return request
		}
	}
	if endpointType == string(constant.EndpointTypeVertexNative) {
		return buildVertexNativeTestRequest(model)
	}
	if channel != nil && channel.Type == constant.ChannelTypeVertexAi {
		if endpointType == string(constant.EndpointTypeAudioSpeech) {
			return &dto.AudioRequest{Model: model, Input: "Hello", Voice: dto.AudioVoice{Name: "Kore"}, ResponseFormat: "wav"}
		}
	}
	if channel != nil && channel.Type == constant.ChannelTypeXunfeiMaas && constant.EndpointType(endpointType) == constant.EndpointTypeAnthropic {
		return &dto.ClaudeRequest{
			Model: model, MaxTokens: lo.ToPtr(uint(16)), Stream: lo.ToPtr(isStream),
			Messages: []dto.ClaudeMessage{{Role: "user", Content: "hi"}},
		}
	}
	if constant.EndpointType(endpointType) == constant.EndpointTypeTypeSafeSystemOne ||
		(endpointType == "" && channel != nil && channel.Type == constant.ChannelTypeTypeSafe) {
		return &dto.TypeSafeRequest{Model: model, Fields: map[string]json.RawMessage{
			"state":     json.RawMessage(`"Please help urgently."`),
			"questions": json.RawMessage(`{"urgent":{"type":"noul","instructions":"Does this message express urgency?"}}`),
		}}
	}
	testResponsesInput := json.RawMessage(`[{"role":"user","content":"hi"}]`)

	// 根据端点类型构建不同的测试请求
	if endpointType != "" {
		switch constant.EndpointType(endpointType) {
		case constant.EndpointTypeOpenAIDecisions, constant.EndpointTypeGeminiDecisions:
			if constant.EndpointType(endpointType) == constant.EndpointTypeGeminiDecisions || (channel != nil && channel.Type == constant.ChannelTypeGemini) {
				return &dto.GeminiDecisionsRequest{Model: model, Fields: map[string]json.RawMessage{
					"input":     json.RawMessage(`"Have a nice day."`),
					"questions": json.RawMessage(`{"greeting":{"type":"noul","instructions":"Is this a friendly greeting?"}}`),
				}}
			}
			if channel != nil && channel.Type == constant.ChannelTypeOpenRouter {
				return &dto.OpenRouterDecisionsRequest{Model: model, Fields: map[string]json.RawMessage{
					"state":     json.RawMessage(`"Have a nice day."`),
					"questions": json.RawMessage(`{"greeting":{"type":"noul","instructions":"Is this a friendly greeting?"}}`),
				}}
			}
			if channel != nil && constant.SupportsNamedDecisions(channel.Type) {
				return &dto.TypeSafeRequest{Model: model, Fields: map[string]json.RawMessage{
					"state":     json.RawMessage(`"Please help urgently."`),
					"questions": json.RawMessage(`{"urgent":{"type":"noul","instructions":"Does this message express urgency?"}}`),
				}}
			}
			return &dto.OpenAIDecisionsRequest{Model: model, Fields: map[string]json.RawMessage{
				"input":     json.RawMessage(`"Have a nice day."`),
				"questions": json.RawMessage(`[{"type":"predicate","name":"greeting","instructions":"Does the text contain a friendly greeting?"}]`),
			}}
		case constant.EndpointTypeEmbeddings, constant.EndpointTypeCohereEmbeddings:
			// 返回 EmbeddingRequest
			return buildTestEmbeddingRequest(model, channel)
		case constant.EndpointTypeModerations:
			return &dto.GeneralOpenAIRequest{Model: model, Input: "Have a nice day."}
		case constant.EndpointTypeImageGeneration:
			// 返回 ImageRequest
			imageRequest := &dto.ImageRequest{
				Model:  model,
				Prompt: "a cute cat",
				N:      lo.ToPtr(uint(1)),
				Size:   "1024x1024",
			}
			if channel != nil && channel.Type == constant.ChannelTypeVolcEngine && common.IsVolcEngineImageGenerationModel(model) {
				imageRequest.Size = "2K"
				if strings.Contains(strings.ToLower(model), "seededit") {
					imageRequest.Image = json.RawMessage(`"https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg"`)
				}
			}
			return imageRequest
		case constant.EndpointTypeJinaRerank, constant.EndpointTypeCohereRerank:
			// 返回 RerankRequest
			return &dto.RerankRequest{
				Model:     model,
				Query:     "What is Deep Learning?",
				Documents: []any{"Deep Learning is a subset of machine learning.", "Machine learning is a field of artificial intelligence."},
				TopN:      lo.ToPtr(2),
			}
		case constant.EndpointTypeOpenAIResponse:
			// 返回 OpenAIResponsesRequest
			return &dto.OpenAIResponsesRequest{
				Model:  model,
				Input:  json.RawMessage(`[{"role":"user","content":"hi"}]`),
				Stream: lo.ToPtr(isStream),
			}
		case constant.EndpointTypeOpenAIResponseCompact:
			// 返回 OpenAIResponsesCompactionRequest
			return &dto.OpenAIResponsesCompactionRequest{
				Model: model,
				Input: testResponsesInput,
			}
		case constant.EndpointTypeAudioSpeech:
			if channel != nil && channel.Type == constant.ChannelTypeQianwenAI {
				voice := "longanhuan_v3.6"
				if strings.HasPrefix(model, "qwen3-tts-") || strings.HasPrefix(model, "qwen-tts") {
					voice = "Cherry"
				}
				if model == "qwen-audio-3.1-tts-next" || strings.HasPrefix(model, "fun-music-") {
					voice = ""
				}
				request := &dto.AudioRequest{Model: model, Input: "你好，这是一次渠道测试。", Voice: dto.AudioVoice{Name: voice}}
				if isStream {
					request.StreamFormat = "sse"
					request.Stream = lo.ToPtr(true)
				}
				return request
			}
			voice := "alloy"
			if channel != nil && channel.Type == constant.ChannelTypeGCP {
				voice = "cmn-CN-Wavenet-A"
			}
			return &dto.AudioRequest{
				Model:          model,
				Input:          "你好，这是一次渠道测试。",
				Voice:          dto.AudioVoice{Name: voice},
				ResponseFormat: "mp3",
			}
		case constant.EndpointTypeAudioTranscription:
			if channel != nil && channel.Type != constant.ChannelTypeGCP {
				return &dto.AudioRequest{Model: model, ResponseFormat: "json"}
			}
			return &dto.AudioRequest{
				Model:          model,
				ResponseFormat: "json",
				Metadata:       json.RawMessage(`{"gcp":{"audio":{"content":"UklGRiQAAABXQVZFZm10IBAAAAABAAEAQB8AAIA+AAACABAAZGF0YQAAAAA="},"config":{"encoding":"LINEAR16","languageCode":"cmn-Hans-CN"},"native_response":false}}`),
			}
		case constant.EndpointTypeAnthropic, constant.EndpointTypeGemini, constant.EndpointTypeOpenAI, constant.EndpointTypeCohereChat:
			// 返回 GeneralOpenAIRequest
			maxTokens := uint(16)
			if constant.EndpointType(endpointType) == constant.EndpointTypeGemini {
				maxTokens = 3000
			}
			req := &dto.GeneralOpenAIRequest{
				Model:  model,
				Stream: lo.ToPtr(isStream),
				Messages: []dto.Message{
					{
						Role:    "user",
						Content: "hi",
					},
				},
				MaxTokens: lo.ToPtr(maxTokens),
			}
			if isStream {
				req.StreamOptions = &dto.StreamOptions{IncludeUsage: common.GetPointer(true)}
			}
			return req
		}
	}

	// 自动检测逻辑（保持原有行为）
	if strings.Contains(strings.ToLower(model), "rerank") {
		return &dto.RerankRequest{
			Model:     model,
			Query:     "What is Deep Learning?",
			Documents: []any{"Deep Learning is a subset of machine learning.", "Machine learning is a field of artificial intelligence."},
			TopN:      lo.ToPtr(2),
		}
	}

	// 先判断是否为 Embedding 模型
	if strings.Contains(strings.ToLower(model), "embedding") ||
		strings.HasPrefix(strings.ToLower(model), "m3e") ||
		strings.Contains(strings.ToLower(model), "bge-") ||
		strings.Contains(strings.ToLower(model), "embed") {
		// 返回 EmbeddingRequest
		return buildTestEmbeddingRequest(model, channel)
	}

	if common.IsImageGenerationModel(model) {
		return &dto.ImageRequest{
			Model:  model,
			Prompt: "a cute cat",
			N:      lo.ToPtr(uint(1)),
			Size:   "1024x1024",
		}
	}

	// Responses compaction models (must use /v1/responses/compact)
	if strings.HasSuffix(model, ratio_setting.CompactModelSuffix) {
		return &dto.OpenAIResponsesCompactionRequest{
			Model: model,
			Input: testResponsesInput,
		}
	}

	// Responses-only models (e.g. codex series)
	if strings.Contains(strings.ToLower(model), "codex") {
		return &dto.OpenAIResponsesRequest{
			Model:  model,
			Input:  json.RawMessage(`[{"role":"user","content":"hi"}]`),
			Stream: lo.ToPtr(isStream),
		}
	}

	// Chat/Completion 请求 - 返回 GeneralOpenAIRequest
	testRequest := &dto.GeneralOpenAIRequest{
		Model:  model,
		Stream: lo.ToPtr(isStream),
		Messages: []dto.Message{
			{
				Role:    "user",
				Content: "hi",
			},
		},
	}
	if isStream {
		testRequest.StreamOptions = &dto.StreamOptions{IncludeUsage: common.GetPointer(true)}
	}

	channelType := constant.ChannelTypeOpenAI
	if channel != nil {
		channelType = channel.Type
	}
	if useOpenAICompletionTokens(model, channelType) {
		testRequest.MaxCompletionTokens = lo.ToPtr(uint(16))
	} else if strings.Contains(model, "thinking") {
		if !strings.Contains(model, "claude") {
			testRequest.MaxTokens = lo.ToPtr(uint(50))
		}
	} else if strings.Contains(model, "gemini") {
		testRequest.MaxTokens = lo.ToPtr(uint(3000))
	} else {
		testRequest.MaxTokens = lo.ToPtr(uint(16))
	}

	return testRequest
}

func buildTestEmbeddingRequest(modelName string, channel *model.Channel) *dto.EmbeddingRequest {
	request := &dto.EmbeddingRequest{
		Model: modelName,
		Input: []any{"hello world"},
	}
	if channel != nil && channel.Type == constant.ChannelTypeCohere {
		request.InputType = "search_document"
		request.EmbeddingTypes = []string{"float"}
	}
	return request
}

func TestChannel(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channel, err := model.CacheGetChannel(channelId)
	if err != nil {
		channel, err = model.GetChannelById(channelId, true)
		if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	//defer func() {
	//	if channel.ChannelInfo.IsMultiKey {
	//		go func() { _ = channel.SaveChannelInfo() }()
	//	}
	//}()
	testModel := c.Query("model")
	endpointType := c.Query("endpoint_type")
	isStream, _ := strconv.ParseBool(c.Query("stream"))
	tik := time.Now()
	result := testChannel(channel, testModel, endpointType, isStream)
	if result.localErr != nil {
		resp := gin.H{
			"success": false,
			"message": result.localErr.Error(),
			"time":    0.0,
		}
		if result.newAPIError != nil {
			resp["error_code"] = result.newAPIError.GetErrorCode()
		}
		if result.rateLimit != nil {
			resp["rate_limit"] = result.rateLimit
		}
		statusCode := http.StatusOK
		if isChannelDailySuccessLimitError(result.newAPIError) {
			statusCode = result.newAPIError.StatusCode
		}
		c.JSON(statusCode, resp)
		return
	}
	tok := time.Now()
	milliseconds := tok.Sub(tik).Milliseconds()
	go channel.UpdateResponseTime(milliseconds)
	consumedTime := float64(milliseconds) / 1000.0
	if result.newAPIError != nil {
		statusCode := http.StatusOK
		if isChannelDailySuccessLimitError(result.newAPIError) {
			statusCode = result.newAPIError.StatusCode
		}
		c.JSON(statusCode, gin.H{
			"success":    false,
			"message":    result.newAPIError.Error(),
			"time":       consumedTime,
			"error_code": result.newAPIError.GetErrorCode(),
			"rate_limit": result.rateLimit,
		})
		return
	}
	resp := gin.H{
		"success":        true,
		"message":        "",
		"time":           consumedTime,
		"upstream_model": result.upstreamModel,
	}
	if result.usage != nil {
		resp["usage"] = result.usage
		if info := relaycommon.GetRelayInfo(result.context); info != nil && info.ChannelMeta != nil && info.ChannelType == constant.ChannelTypeTavily {
			resp["usage"] = gin.H{"credits": info.TavilyCredits}
		}
	}
	if result.responseSummary != nil {
		resp["response_summary"] = result.responseSummary
	}
	if result.rateLimit != nil {
		resp["rate_limit"] = result.rateLimit
	}
	c.JSON(http.StatusOK, resp)
}

var testAllChannelsLock sync.Mutex
var testAllChannelsRunning bool = false

func testAllChannels(notify bool) error {

	testAllChannelsLock.Lock()
	if testAllChannelsRunning {
		testAllChannelsLock.Unlock()
		return errors.New("测试已在运行中")
	}
	testAllChannelsRunning = true
	testAllChannelsLock.Unlock()
	channels, getChannelErr := model.GetAllChannels(0, 0, true, false)
	if getChannelErr != nil {
		return getChannelErr
	}
	var disableThreshold = int64(common.ChannelDisableThreshold * 1000)
	if disableThreshold == 0 {
		disableThreshold = 10000000 // a impossible value
	}
	gopool.Go(func() {
		// 使用 defer 确保无论如何都会重置运行状态，防止死锁
		defer func() {
			testAllChannelsLock.Lock()
			testAllChannelsRunning = false
			testAllChannelsLock.Unlock()
		}()

		for _, channel := range channels {
			if channel.Status == common.ChannelStatusManuallyDisabled {
				continue
			}
			isChannelEnabled := channel.Status == common.ChannelStatusEnabled
			tik := time.Now()
			result := testChannel(channel, "", "", shouldUseStreamForAutomaticChannelTest(channel))
			tok := time.Now()
			milliseconds := tok.Sub(tik).Milliseconds()

			shouldBanChannel := false
			newAPIError := result.newAPIError
			// request error disables the channel
			if newAPIError != nil {
				shouldBanChannel = service.ShouldDisableChannel(result.newAPIError)
			}

			// 当错误检查通过，才检查响应时间
			if common.AutomaticDisableChannelEnabled && !shouldBanChannel {
				if milliseconds > disableThreshold {
					err := fmt.Errorf("响应时间 %.2fs 超过阈值 %.2fs", float64(milliseconds)/1000.0, float64(disableThreshold)/1000.0)
					newAPIError = types.NewOpenAIError(err, types.ErrorCodeChannelResponseTimeExceeded, http.StatusRequestTimeout)
					shouldBanChannel = true
				}
			}

			// disable channel
			if isChannelEnabled && shouldBanChannel && channel.GetAutoBan() {
				processChannelError(result.context, *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, common.GetContextKeyString(result.context, constant.ContextKeyChannelKey), channel.GetAutoBan()), newAPIError)
			}

			// enable channel
			if !isChannelEnabled && service.ShouldEnableChannel(newAPIError, channel.Status) {
				service.EnableChannel(channel.Id, common.GetContextKeyString(result.context, constant.ContextKeyChannelKey), channel.Name)
			}

			channel.UpdateResponseTime(milliseconds)
			time.Sleep(common.RequestInterval)
		}

		if notify {
			service.NotifyRootUser(dto.NotifyTypeChannelTest, "通道测试完成", "所有通道测试已完成")
		}
	})
	return nil
}

func TestAllChannels(c *gin.Context) {
	err := testAllChannels(true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

var autoTestChannelsOnce sync.Once

func AutomaticallyTestChannels() {
	// 只在Master节点定时测试渠道
	if !common.IsMasterNode {
		return
	}
	autoTestChannelsOnce.Do(func() {
		for {
			if !operation_setting.GetMonitorSetting().AutoTestChannelEnabled {
				time.Sleep(1 * time.Minute)
				continue
			}
			for {
				frequency := operation_setting.GetMonitorSetting().AutoTestChannelMinutes
				time.Sleep(time.Duration(int(math.Round(frequency))) * time.Minute)
				common.SysLog(fmt.Sprintf("automatically test channels with interval %f minutes", frequency))
				common.SysLog("automatically testing all channels")
				_ = testAllChannels(false)
				common.SysLog("automatically channel test finished")
				if !operation_setting.GetMonitorSetting().AutoTestChannelEnabled {
					break
				}
			}
		}
	})
}
