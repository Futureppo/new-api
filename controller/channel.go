package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaychannel "github.com/QuantumNous/new-api/relay/channel"
	awsChannel "github.com/QuantumNous/new-api/relay/channel/aws"
	"github.com/QuantumNous/new-api/relay/channel/bilibili"
	"github.com/QuantumNous/new-api/relay/channel/bilibili_web"
	"github.com/QuantumNous/new-api/relay/channel/cline"
	"github.com/QuantumNous/new-api/relay/channel/cohere"
	"github.com/QuantumNous/new-api/relay/channel/gemini"
	"github.com/QuantumNous/new-api/relay/channel/gmicloud"
	"github.com/QuantumNous/new-api/relay/channel/mimo"
	"github.com/QuantumNous/new-api/relay/channel/mistral"
	mistralconsole "github.com/QuantumNous/new-api/relay/channel/mistral_console"
	modalchannel "github.com/QuantumNous/new-api/relay/channel/modal"
	"github.com/QuantumNous/new-api/relay/channel/ollama"
	"github.com/QuantumNous/new-api/relay/channel/openrouter"
	"github.com/QuantumNous/new-api/relay/channel/qianwen"
	"github.com/QuantumNous/new-api/relay/channel/selfhost"
	"github.com/QuantumNous/new-api/relay/channel/tavily"
	"github.com/QuantumNous/new-api/relay/channel/typesafe"
	"github.com/QuantumNous/new-api/relay/channel/vertex"
	"github.com/QuantumNous/new-api/relay/channel/xfyun_maas"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

type OpenAIModel struct {
	ID         string         `json:"id"`
	Object     string         `json:"object"`
	Created    int64          `json:"created"`
	OwnedBy    string         `json:"owned_by"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Permission []struct {
		ID                 string `json:"id"`
		Object             string `json:"object"`
		Created            int64  `json:"created"`
		AllowCreateEngine  bool   `json:"allow_create_engine"`
		AllowSampling      bool   `json:"allow_sampling"`
		AllowLogprobs      bool   `json:"allow_logprobs"`
		AllowSearchIndices bool   `json:"allow_search_indices"`
		AllowView          bool   `json:"allow_view"`
		AllowFineTuning    bool   `json:"allow_fine_tuning"`
		Organization       string `json:"organization"`
		Group              string `json:"group"`
		IsBlocking         bool   `json:"is_blocking"`
	} `json:"permission"`
	Root   string `json:"root"`
	Parent string `json:"parent"`
}

type OpenAIModelsResponse struct {
	Data    []OpenAIModel `json:"data"`
	Success bool          `json:"success"`
}

func parseStatusFilter(statusParam string) int {
	switch strings.ToLower(statusParam) {
	case "enabled", "1":
		return common.ChannelStatusEnabled
	case "disabled", "0":
		return 0
	default:
		return -1
	}
}

func clearChannelInfo(channel *model.Channel) {
	if channel.ChannelInfo.IsMultiKey {
		channel.ChannelInfo.MultiKeyDisabledReason = nil
		channel.ChannelInfo.MultiKeyDisabledTime = nil
	}
}

func GetAllChannels(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	channelData := make([]*model.Channel, 0)
	idSort, _ := strconv.ParseBool(c.Query("id_sort"))
	enableTagMode, _ := strconv.ParseBool(c.Query("tag_mode"))
	statusParam := c.Query("status")
	// statusFilter: -1 all, 1 enabled, 0 disabled (include auto & manual)
	statusFilter := parseStatusFilter(statusParam)
	// type filter
	typeStr := c.Query("type")
	typeFilter := -1
	if typeStr != "" {
		if t, err := strconv.Atoi(typeStr); err == nil {
			typeFilter = t
		}
	}

	var total int64

	if enableTagMode {
		tags, err := model.GetPaginatedTags(pageInfo.GetStartIdx(), pageInfo.GetPageSize())
		if err != nil {
			common.SysError("failed to get paginated tags: " + err.Error())
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "获取标签失败，请稍后重试"})
			return
		}
		for _, tag := range tags {
			if tag == nil || *tag == "" {
				continue
			}
			tagChannels, err := model.GetChannelsByTag(*tag, idSort, false)
			if err != nil {
				continue
			}
			filtered := make([]*model.Channel, 0)
			for _, ch := range tagChannels {
				if statusFilter == common.ChannelStatusEnabled && ch.Status != common.ChannelStatusEnabled {
					continue
				}
				if statusFilter == 0 && ch.Status == common.ChannelStatusEnabled {
					continue
				}
				if typeFilter >= 0 && ch.Type != typeFilter {
					continue
				}
				filtered = append(filtered, ch)
			}
			channelData = append(channelData, filtered...)
		}
		total, _ = model.CountAllTags()
	} else {
		baseQuery := model.DB.Model(&model.Channel{})
		if typeFilter >= 0 {
			baseQuery = baseQuery.Where("type = ?", typeFilter)
		}
		if statusFilter == common.ChannelStatusEnabled {
			baseQuery = baseQuery.Where("status = ?", common.ChannelStatusEnabled)
		} else if statusFilter == 0 {
			baseQuery = baseQuery.Where("status != ?", common.ChannelStatusEnabled)
		}

		baseQuery.Count(&total)

		order := "priority desc"
		if idSort {
			order = "id desc"
		}

		err := baseQuery.Order(order).Limit(pageInfo.GetPageSize()).Offset(pageInfo.GetStartIdx()).Omit("key").Find(&channelData).Error
		if err != nil {
			common.SysError("failed to get channels: " + err.Error())
			c.JSON(http.StatusOK, gin.H{"success": false, "message": "获取渠道列表失败，请稍后重试"})
			return
		}
	}

	for _, datum := range channelData {
		model.NormalizeChannelDailySuccess(datum)
		clearChannelInfo(datum)
	}

	countQuery := model.DB.Model(&model.Channel{})
	if statusFilter == common.ChannelStatusEnabled {
		countQuery = countQuery.Where("status = ?", common.ChannelStatusEnabled)
	} else if statusFilter == 0 {
		countQuery = countQuery.Where("status != ?", common.ChannelStatusEnabled)
	}
	var results []struct {
		Type  int64
		Count int64
	}
	_ = countQuery.Select("type, count(*) as count").Group("type").Find(&results).Error
	typeCounts := make(map[int64]int64)
	for _, r := range results {
		typeCounts[r.Type] = r.Count
	}
	common.ApiSuccess(c, gin.H{
		"items":       channelData,
		"total":       total,
		"page":        pageInfo.GetPage(),
		"page_size":   pageInfo.GetPageSize(),
		"type_counts": typeCounts,
	})
	return
}

func buildFetchModelsHeaders(channel *model.Channel, key string) (http.Header, error) {
	var headers http.Header
	switch channel.Type {
	case constant.ChannelTypeBilibili, constant.ChannelTypeBilibiliWeb:
		headers = make(http.Header)
		headers.Set("User-Agent", bilibili.UserAgent)
		if key = strings.TrimSpace(key); key != "" {
			headers.Set("Authorization", "Bearer "+key)
		}
	case constant.ChannelTypeMiMo, constant.ChannelTypeAzure:
		headers = make(http.Header)
		headers.Set("api-key", key)
	case constant.ChannelTypeAnthropic:
		headers = GetClaudeAuthHeader(key)
	default:
		headers = GetAuthHeader(key)
	}
	if channel.Type == constant.ChannelTypeCline {
		cline.SetClientHeaders(headers)
	}

	headerOverride := channel.GetHeaderOverride()
	for k, v := range headerOverride {
		if relaychannel.IsHeaderPassthroughRuleKey(k) {
			continue
		}
		str, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("invalid header override for key %s", k)
		}
		if strings.Contains(str, "{api_key}") {
			str = strings.ReplaceAll(str, "{api_key}", key)
		}
		headers.Set(k, str)
	}
	if channel.Type == constant.ChannelTypeCline {
		headers.Set("User-Agent", cline.UserAgent)
	}
	if channel.Type == constant.ChannelTypeKilo && (channel.GetOtherSettings().KiloAnonymousEnabled || strings.TrimSpace(key) == "") {
		headers.Del("Authorization")
	}
	if constant.IsSelfHostedChannel(channel.Type) && strings.TrimSpace(key) == "" {
		headers.Del("Authorization")
	}

	return headers, nil
}

func resolveFetchModelsURL(channelType int, baseURL string, customModelListURL string) string {
	if customURL := strings.TrimSpace(customModelListURL); customURL != "" {
		return customURL
	}

	baseURL = strings.TrimRight(baseURL, "/")
	switch channelType {
	case constant.ChannelTypeBilibili:
		return bilibili.NormalizeBaseURL(baseURL) + "/v1/models"
	case constant.ChannelTypeOpenRouter:
		return openrouter.NormalizeBaseURL(baseURL) + "/v1/models?output_modalities=all"
	case constant.ChannelTypeVLLM, constant.ChannelTypeLiteLLM:
		return selfhost.NormalizeBaseURL(baseURL) + "/v1/models"
	case constant.ChannelTypeCline:
		return cline.NormalizeBaseURL(baseURL) + "/v1/models"
	case constant.ChannelTypeMiMo:
		return mimo.NormalizeBaseURL(baseURL) + "/v1/models"
	case constant.ChannelTypeQianwenAI:
		return qianwen.NormalizeBaseURL(baseURL) + "/compatible-mode/v1/models"
	case constant.ChannelTypeTypeSafe:
		return typesafe.NormalizeBaseURL(baseURL) + "/v1/models"
	case constant.ChannelTypeKilo:
		return baseURL + "/models"
	case constant.ChannelTypeAli:
		return fmt.Sprintf("%s/compatible-mode/v1/models", baseURL)
	case constant.ChannelTypeZhipu_v4:
		if plan, ok := constant.ChannelSpecialBases[baseURL]; ok && plan.OpenAIBaseURL != "" {
			return fmt.Sprintf("%s/models", strings.TrimRight(plan.OpenAIBaseURL, "/"))
		}
		return fmt.Sprintf("%s/api/paas/v4/models", baseURL)
	case constant.ChannelTypeVolcEngine:
		if plan, ok := constant.ChannelSpecialBases[baseURL]; ok && plan.OpenAIBaseURL != "" {
			return fmt.Sprintf("%s/models", strings.TrimRight(plan.OpenAIBaseURL, "/"))
		}
		return fmt.Sprintf("%s/models", common.GetVolcEngineArkDataPlaneBaseURL(baseURL))
	case constant.ChannelTypeMoonshot:
		if plan, ok := constant.ChannelSpecialBases[baseURL]; ok && plan.OpenAIBaseURL != "" {
			return fmt.Sprintf("%s/models", strings.TrimRight(plan.OpenAIBaseURL, "/"))
		}
		return fmt.Sprintf("%s/v1/models", baseURL)
	case constant.ChannelTypeModal:
		return fmt.Sprintf("%s/v1/models", modalchannel.NormalizeBaseURL(baseURL))
	case constant.ChannelTypeMistral:
		return mistral.NormalizeBaseURL(baseURL) + "/v1/models"
	default:
		return fmt.Sprintf("%s/v1/models", baseURL)
	}
}

func fetchOpenAICompatibleModelIDs(channel *model.Channel, fetchURL string, key string) ([]string, error) {
	headers, err := buildFetchModelsHeaders(channel, key)
	if err != nil {
		return nil, err
	}

	body, err := GetResponseBody(http.MethodGet, fetchURL, channel, headers)
	if err != nil {
		return nil, err
	}

	ids, parsed := parseModelIDsFromResponseBody(body)
	if parsed {
		return normalizeModelNames(ids), nil
	}

	return nil, fmt.Errorf("failed to parse model list response")
}

func fetchGMICloudModelIDs(channel *model.Channel, baseURL string, key string) ([]string, error) {
	llmModels, err := fetchOpenAICompatibleModelIDs(
		channel,
		resolveFetchModelsURL(channel.Type, baseURL, ""),
		key,
	)
	if err != nil {
		return nil, fmt.Errorf("fetch GMICLOUD LLM models failed: %w", err)
	}

	headers, err := buildFetchModelsHeaders(channel, key)
	if err != nil {
		return nil, err
	}
	taskModelsURL := gmicloud.ResolveTaskBaseURL(baseURL) + gmicloud.TaskModelsPath
	body, err := GetResponseBody(http.MethodGet, taskModelsURL, channel, headers)
	if err != nil {
		return nil, fmt.Errorf("fetch GMICLOUD task models failed: %w", err)
	}
	var taskModels struct {
		ModelIDs []string `json:"model_ids"`
	}
	if err := common.Unmarshal(body, &taskModels); err != nil {
		return nil, fmt.Errorf("parse GMICLOUD task models failed: %w", err)
	}
	if taskModels.ModelIDs == nil {
		return nil, fmt.Errorf("parse GMICLOUD task models failed: model_ids is missing")
	}

	supportedTaskModels := make([]string, 0, len(gmicloud.TaskModelList))
	for _, modelID := range taskModels.ModelIDs {
		if gmicloud.IsTaskModel(modelID) {
			supportedTaskModels = append(supportedTaskModels, modelID)
		}
	}

	return normalizeModelNames(append(llmModels, supportedTaskModels...)), nil
}

func parseModelIDsFromResponseBody(body []byte) ([]string, bool) {
	var envelope map[string]json.RawMessage
	if err := common.Unmarshal(body, &envelope); err != nil {
		return nil, false
	}

	if _, exists := envelope["data"]; exists {
		var result OpenAIModelsResponse
		if err := common.Unmarshal(body, &result); err != nil {
			return nil, false
		}
		ids := make([]string, 0, len(result.Data))
		for _, item := range result.Data {
			ids = append(ids, item.ID)
		}
		return ids, true
	}

	if _, exists := envelope["models"]; exists {
		var cohereResult cohere.CohereModelsResponse
		if err := common.Unmarshal(body, &cohereResult); err != nil {
			return nil, false
		}
		ids := make([]string, 0, len(cohereResult.Models))
		for _, item := range cohereResult.Models {
			ids = append(ids, item.Name)
		}
		return ids, true
	}

	return nil, false
}

func buildCohereModelsURL(baseURL string, endpoint string, pageToken string) (string, error) {
	u, err := url.Parse(fmt.Sprintf("%s/v1/models", strings.TrimRight(baseURL, "/")))
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("page_size", "1000")
	query.Set("endpoint", endpoint)
	if pageToken != "" {
		query.Set("page_token", pageToken)
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func fetchCohereModelIDs(channel *model.Channel, baseURL string, key string) ([]string, error) {
	headers, err := buildFetchModelsHeaders(channel, key)
	if err != nil {
		return nil, err
	}

	models := make([]string, 0)
	for _, endpoint := range []string{"chat", "rerank", "embed"} {
		pageToken := ""
		for {
			fetchURL, err := buildCohereModelsURL(baseURL, endpoint, pageToken)
			if err != nil {
				return nil, err
			}
			body, err := GetResponseBody(http.MethodGet, fetchURL, channel, headers)
			if err != nil {
				return nil, err
			}

			var result cohere.CohereModelsResponse
			if err := common.Unmarshal(body, &result); err != nil {
				return nil, err
			}
			for _, item := range result.Models {
				models = append(models, item.Name)
			}
			if result.NextPageToken == "" {
				break
			}
			pageToken = result.NextPageToken
		}
	}

	models = normalizeModelNames(models)
	sort.Strings(models)
	return models, nil
}

func fetchChannelModelIDsWithKeyContext(ctx context.Context, channel *model.Channel, baseURL string, key string, customModelListURL string) ([]string, error) {
	if channel == nil {
		return nil, fmt.Errorf("channel is nil")
	}
	if channel.Type == constant.ChannelTypeTavily && strings.TrimSpace(customModelListURL) == "" {
		return append([]string(nil), tavily.ModelList...), nil
	}
	if channel.Type == constant.ChannelTypeBilibiliWeb && strings.TrimSpace(customModelListURL) == "" {
		if err := bilibili.ValidateBaseURL(baseURL); err != nil {
			return nil, err
		}
		return append([]string(nil), bilibili_web.ModelList...), nil
	}
	if channel.Type == constant.ChannelTypeBilibili && strings.TrimSpace(customModelListURL) == "" {
		if err := bilibili.ValidateBaseURL(baseURL); err != nil {
			return nil, err
		}
	}
	if constant.IsSelfHostedChannel(channel.Type) && strings.TrimSpace(customModelListURL) == "" {
		if err := selfhost.ValidateBaseURL(baseURL); err != nil {
			return nil, err
		}
	}
	if channel.Type == constant.ChannelTypeXunfeiMaas && strings.TrimSpace(customModelListURL) == "" {
		return nil, fmt.Errorf("讯飞星辰 MaaS 未提供公开模型列表接口，请从模型预设选择或手动填写已启用的模型 ID")
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	customModelListURL = strings.TrimSpace(customModelListURL)

	if customModelListURL == "" && channel.Type == constant.ChannelTypeOllama {
		models, err := ollama.FetchOllamaModels(baseURL, key)
		if err != nil {
			return nil, fmt.Errorf("获取Ollama模型失败: %w", err)
		}
		names := make([]string, 0, len(models))
		for _, modelInfo := range models {
			names = append(names, modelInfo.Name)
		}
		return normalizeModelNames(names), nil
	}

	if customModelListURL == "" && channel.Type == constant.ChannelTypeGemini {
		models, err := gemini.FetchGeminiModels(baseURL, key, channel.GetSetting().Proxy)
		if err != nil {
			return nil, fmt.Errorf("获取Gemini模型失败: %w", err)
		}
		return normalizeModelNames(models), nil
	}

	if customModelListURL == "" && channel.Type == constant.ChannelTypeVertexAi {
		if channel.GetOtherSettings().VertexKeyType == dto.VertexKeyTypeAPIKey {
			return nil, fmt.Errorf("Vertex 官方模型列表不支持 API Key，请使用服务账号 JSON 或配置自定义模型列表 API")
		}
		models, err := vertex.FetchGoogleModels(ctx, baseURL, key, channel.Other, channel.GetSetting().Proxy)
		if err != nil {
			return nil, fmt.Errorf("获取 Vertex 模型失败: %w", err)
		}
		return normalizeModelNames(models), nil
	}

	if customModelListURL == "" && channel.Type == constant.ChannelTypeAws {
		models, err := awsChannel.FetchClaudeModels(
			ctx,
			key,
			channel.GetOtherSettings().AwsKeyType,
			channel.GetSetting().Proxy,
		)
		if err != nil {
			return nil, fmt.Errorf("获取 AWS Claude 模型失败: %w", err)
		}
		return normalizeModelNames(models), nil
	}

	if customModelListURL == "" && channel.Type == constant.ChannelTypeCohere {
		models, err := fetchCohereModelIDs(channel, baseURL, key)
		if err != nil {
			return nil, fmt.Errorf("fetch Cohere models failed: %w", err)
		}
		return models, nil
	}

	if customModelListURL == "" && channel.Type == constant.ChannelTypeMistralConsole {
		return append([]string(nil), mistralconsole.ModelList...), nil
	}

	if customModelListURL == "" && channel.Type == constant.ChannelTypeGMICloud {
		return fetchGMICloudModelIDs(channel, baseURL, key)
	}

	fetchURL := resolveFetchModelsURL(channel.Type, baseURL, customModelListURL)
	if channel.Type == constant.ChannelTypeCline {
		return fetchClineModelIDs(ctx, channel, baseURL, key, customModelListURL, channel.GetOtherSettings().ShouldSyncClineFreeModels())
	}
	if channel.Type == constant.ChannelTypeMiMo && customModelListURL == "" {
		models, err := fetchOpenAICompatibleModelIDs(channel, fetchURL, key)
		if err != nil {
			return nil, err
		}
		return mimo.SupplementModels(models), nil
	}
	if channel.Type == constant.ChannelTypeKilo {
		return fetchKiloModelIDs(channel, fetchURL, key, channel.GetOtherSettings().KiloFreeModelSyncEnabled)
	}
	if isOpenCodeManagedModelSyncEnabled(channel, channel.GetOtherSettings()) {
		return fetchOpenCodeFreeModelIDs(channel, fetchURL, key)
	}
	return fetchOpenAICompatibleModelIDs(channel, fetchURL, key)
}

func fetchChannelModelIDsWithKey(channel *model.Channel, baseURL string, key string, customModelListURL string) ([]string, error) {
	return fetchChannelModelIDsWithKeyContext(context.Background(), channel, baseURL, key, customModelListURL)
}

func FetchUpstreamModels(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}

	channel, err := model.GetChannelById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	if channel.Type == constant.ChannelTypeCline {
		settings := channel.GetOtherSettings()
		if value, exists := c.GetQuery("cline_free_only"); exists {
			freeOnly, parseErr := strconv.ParseBool(value)
			if parseErr != nil {
				common.ApiError(c, fmt.Errorf("invalid cline_free_only"))
				return
			}
			settings.ClineFreeModelSyncEnabled = &freeOnly
		}
		channel.SetOtherSettings(settings)
	}
	if channel.Type == constant.ChannelTypeKilo {
		settings := channel.GetOtherSettings()
		if value, exists := c.GetQuery("kilo_free_only"); exists {
			freeOnly, parseErr := strconv.ParseBool(value)
			if parseErr != nil {
				common.ApiError(c, fmt.Errorf("invalid kilo_free_only"))
				return
			}
			settings.KiloFreeModelSyncEnabled = freeOnly
		}
		channel.SetOtherSettings(settings)
	}
	if channel.Type == constant.ChannelTypeOpenCode {
		if value, exists := c.GetQuery("opencode_free_only"); exists {
			freeOnly, parseErr := strconv.ParseBool(value)
			if parseErr != nil {
				common.ApiError(c, fmt.Errorf("invalid opencode_free_only"))
				return
			}
			settings := channel.GetOtherSettings()
			settings.OpenCodeFreeModelSyncEnabled = freeOnly
			channel.SetOtherSettings(settings)
		}
	}
	ids, err := fetchChannelUpstreamModelIDs(channel)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": fmt.Sprintf("获取模型列表失败: %s", err.Error()),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    ids,
	})
}

func FixChannelsAbilities(c *gin.Context) {
	success, fails, err := model.FixAbility()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"success": success,
			"fails":   fails,
		},
	})
}

func SearchChannels(c *gin.Context) {
	keyword := c.Query("keyword")
	group := c.Query("group")
	modelKeyword := c.Query("model")
	statusParam := c.Query("status")
	statusFilter := parseStatusFilter(statusParam)
	idSort, _ := strconv.ParseBool(c.Query("id_sort"))
	enableTagMode, _ := strconv.ParseBool(c.Query("tag_mode"))
	channelData := make([]*model.Channel, 0)
	if enableTagMode {
		tags, err := model.SearchTags(keyword, group, modelKeyword, idSort)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		for _, tag := range tags {
			if tag != nil && *tag != "" {
				tagChannel, err := model.GetChannelsByTag(*tag, idSort, false)
				if err == nil {
					channelData = append(channelData, tagChannel...)
				}
			}
		}
	} else {
		channels, err := model.SearchChannels(keyword, group, modelKeyword, idSort)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		channelData = channels
	}

	if statusFilter == common.ChannelStatusEnabled || statusFilter == 0 {
		filtered := make([]*model.Channel, 0, len(channelData))
		for _, ch := range channelData {
			if statusFilter == common.ChannelStatusEnabled && ch.Status != common.ChannelStatusEnabled {
				continue
			}
			if statusFilter == 0 && ch.Status == common.ChannelStatusEnabled {
				continue
			}
			filtered = append(filtered, ch)
		}
		channelData = filtered
	}

	// calculate type counts for search results
	typeCounts := make(map[int64]int64)
	for _, channel := range channelData {
		typeCounts[int64(channel.Type)]++
	}

	typeParam := c.Query("type")
	typeFilter := -1
	if typeParam != "" {
		if tp, err := strconv.Atoi(typeParam); err == nil {
			typeFilter = tp
		}
	}

	if typeFilter >= 0 {
		filtered := make([]*model.Channel, 0, len(channelData))
		for _, ch := range channelData {
			if ch.Type == typeFilter {
				filtered = append(filtered, ch)
			}
		}
		channelData = filtered
	}

	page, _ := strconv.Atoi(c.DefaultQuery("p", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	total := len(channelData)
	startIdx := (page - 1) * pageSize
	if startIdx > total {
		startIdx = total
	}
	endIdx := startIdx + pageSize
	if endIdx > total {
		endIdx = total
	}

	pagedData := channelData[startIdx:endIdx]

	for _, datum := range pagedData {
		model.NormalizeChannelDailySuccess(datum)
		clearChannelInfo(datum)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"items":       pagedData,
			"total":       total,
			"type_counts": typeCounts,
		},
	})
	return
}

func GetChannel(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channel, err := model.GetChannelById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if channel != nil {
		model.NormalizeChannelDailySuccess(channel)
		clearChannelInfo(channel)
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    channel,
	})
	return
}

// GetChannelKey 获取渠道密钥（需要通过安全验证中间件）
// 此函数依赖 SecureVerificationRequired 中间件，确保用户已通过安全验证
func GetChannelKey(c *gin.Context) {
	userId := c.GetInt("id")
	channelId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, fmt.Errorf("渠道ID格式错误: %v", err))
		return
	}

	// 获取渠道信息（包含密钥）
	channel, err := model.GetChannelById(channelId, true)
	if err != nil {
		common.ApiError(c, fmt.Errorf("获取渠道信息失败: %v", err))
		return
	}

	if channel == nil {
		common.ApiError(c, fmt.Errorf("渠道不存在"))
		return
	}

	// 记录操作日志
	model.RecordLog(userId, model.LogTypeSystem, fmt.Sprintf("查看渠道密钥信息 (渠道ID: %d)", channelId))

	// 返回渠道密钥
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "获取成功",
		"data": map[string]interface{}{
			"key": channel.Key,
		},
	})
}

// validateTwoFactorAuth 统一的2FA验证函数
func validateTwoFactorAuth(twoFA *model.TwoFA, code string) bool {
	// 尝试验证TOTP
	if cleanCode, err := common.ValidateNumericCode(code); err == nil {
		if isValid, _ := twoFA.ValidateTOTPAndUpdateUsage(cleanCode); isValid {
			return true
		}
	}

	// 尝试验证备用码
	if isValid, err := twoFA.ValidateBackupCodeAndUpdateUsage(code); err == nil && isValid {
		return true
	}

	return false
}

// validateChannel 通用的渠道校验函数
func validateChannel(channel *model.Channel, isAdd bool) error {
	if channel == nil {
		return fmt.Errorf("channel cannot be empty")
	}
	if channel.Type == constant.ChannelTypeQianwenAI {
		if isAdd || channel.BaseURL != nil {
			if err := qianwen.ValidateBaseURL(channel.GetBaseURL()); err != nil {
				return err
			}
			channel.BaseURL = common.GetPointer(qianwen.NormalizeBaseURL(channel.GetBaseURL()))
		}
		if isAdd && (channel.TestModel == nil || strings.TrimSpace(*channel.TestModel) == "") {
			channel.TestModel = common.GetPointer(qianwen.DefaultTestModel)
		}
	}
	if channel.Type == constant.ChannelTypeXunfeiMaas && (isAdd || channel.BaseURL != nil) {
		channel.BaseURL = common.GetPointer(xfyun_maas.NormalizeBaseURL(channel.GetBaseURL()))
	}
	if channel.Type == constant.ChannelTypeCline && (isAdd || channel.BaseURL != nil) {
		channel.BaseURL = common.GetPointer(cline.NormalizeBaseURL(channel.GetBaseURL()))
	}
	if isAdd && channel.Type == constant.ChannelTypeMiMo && (channel.TestModel == nil || strings.TrimSpace(*channel.TestModel) == "") {
		channel.TestModel = common.GetPointer(mimo.DefaultTestModel)
	}
	if channel.Type == constant.ChannelTypeBilibili || channel.Type == constant.ChannelTypeBilibiliWeb {
		if isAdd || channel.BaseURL != nil {
			if err := bilibili.ValidateBaseURL(channel.GetBaseURL()); err != nil {
				return err
			}
			channel.BaseURL = common.GetPointer(bilibili.NormalizeBaseURL(channel.GetBaseURL()))
		}
		if isAdd && (channel.TestModel == nil || strings.TrimSpace(*channel.TestModel) == "") {
			testModel := bilibili.DefaultModel
			if channel.Type == constant.ChannelTypeBilibiliWeb {
				testModel = bilibili_web.DefaultModel
			}
			channel.TestModel = common.GetPointer(testModel)
		}
	}
	if channel.Type == constant.ChannelTypeBilibiliWeb {
		if err := validateBilibiliWebSettings(channel.OtherSettings); err != nil {
			return err
		}
	}
	// 校验 channel settings
	if err := channel.ValidateSettings(); err != nil {
		return fmt.Errorf("渠道额外设置[channel setting] 格式错误：%s", err.Error())
	}
	if channel.RetryTimes != nil && *channel.RetryTimes < 0 {
		return fmt.Errorf("失败重试次数不能小于 0")
	}
	if channel.DailySuccessLimit < 0 {
		return fmt.Errorf("每日成功次数限额不能小于 0")
	}

	// 如果是添加操作，检查 channel 和 key 是否为空
	if isAdd {
		if channel.Key == "" && !constant.IsKeyOptionalChannel(channel.Type) && !(channel.Type == constant.ChannelTypeKilo && channel.GetOtherSettings().KiloAnonymousEnabled) {
			return fmt.Errorf("channel cannot be empty")
		}

		// 检查模型名称长度是否超过 255
		for _, m := range channel.GetModels() {
			if len(m) > 255 {
				return fmt.Errorf("模型名称过长: %s", m)
			}
		}
	}

	// VertexAI 特殊校验
	if channel.Type == constant.ChannelTypeVertexAi {
		if err := vertex.ValidateRegionConfig(channel.Other); err != nil {
			return err
		}
	}

	if constant.IsSelfHostedChannel(channel.Type) && (isAdd || channel.BaseURL != nil) {
		if err := selfhost.ValidateBaseURL(channel.GetBaseURL()); err != nil {
			return err
		}
	}
	// Modal deployments have per-app URLs. Accept both the deployment origin
	// and Modal's full curl-example endpoint, then store a canonical origin.
	if channel.Type == constant.ChannelTypeModal {
		baseURL := modalchannel.NormalizeBaseURL(channel.GetBaseURL())
		parsedURL, err := url.Parse(baseURL)
		if baseURL == "" || err != nil || parsedURL.Host == "" || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
			return fmt.Errorf("Modal 渠道必须填写有效的部署地址")
		}
		channel.BaseURL = common.GetPointer(baseURL)

		settings := dto.ChannelOtherSettings{}
		if strings.TrimSpace(channel.OtherSettings) != "" {
			if err := common.UnmarshalJsonStr(channel.OtherSettings, &settings); err != nil {
				return fmt.Errorf("Modal 渠道额外设置格式错误：%w", err)
			}
		}
		if settings.ModalKeepaliveIntervalSeconds < 0 {
			return fmt.Errorf("Modal 测活间隔不能小于 0")
		}
		if settings.ModalKeepaliveEnabled && settings.ModalKeepaliveIntervalSeconds == 0 {
			settings.ModalKeepaliveIntervalSeconds = dto.ModalKeepaliveDefaultIntervalSeconds
			channel.SetOtherSettings(settings)
		}
	}

	// Codex OAuth key validation (optional, only when JSON object is provided)
	if channel.Type == constant.ChannelTypeCodex {
		trimmedKey := strings.TrimSpace(channel.Key)
		if isAdd || trimmedKey != "" {
			if !strings.HasPrefix(trimmedKey, "{") {
				return fmt.Errorf("Codex key must be a valid JSON object")
			}
			var keyMap map[string]any
			if err := common.Unmarshal([]byte(trimmedKey), &keyMap); err != nil {
				return fmt.Errorf("Codex key must be a valid JSON object")
			}
			if v, ok := keyMap["access_token"]; !ok || v == nil || strings.TrimSpace(fmt.Sprintf("%v", v)) == "" {
				return fmt.Errorf("Codex key JSON must include access_token")
			}
			if v, ok := keyMap["account_id"]; !ok || v == nil || strings.TrimSpace(fmt.Sprintf("%v", v)) == "" {
				return fmt.Errorf("Codex key JSON must include account_id")
			}
		}
	}

	return nil
}

func validateBilibiliWebSettings(raw string) error {
	var options dto.ChannelOtherSettings
	if strings.TrimSpace(raw) != "" {
		if err := common.UnmarshalJsonStr(raw, &options); err != nil {
			return fmt.Errorf("invalid Bilibili Web settings: %w", err)
		}
	}
	return bilibili_web.ValidateLanguages(options.BilibiliWebSourceLanguage, options.BilibiliWebTargetLanguage)
}

func RefreshCodexChannelCredential(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, fmt.Errorf("invalid channel id: %w", err))
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	oauthKey, ch, err := service.RefreshCodexChannelCredential(ctx, channelId, service.CodexCredentialRefreshOptions{ResetCaches: true})
	if err != nil {
		common.SysError("failed to refresh codex channel credential: " + err.Error())
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "刷新凭证失败，请稍后重试"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "refreshed",
		"data": gin.H{
			"expires_at":   oauthKey.Expired,
			"last_refresh": oauthKey.LastRefresh,
			"account_id":   oauthKey.AccountID,
			"email":        oauthKey.Email,
			"channel_id":   ch.Id,
			"channel_type": ch.Type,
			"channel_name": ch.Name,
		},
	})
}

type AddChannelRequest struct {
	Mode                      string                `json:"mode"`
	MultiKeyMode              constant.MultiKeyMode `json:"multi_key_mode"`
	BatchAddSetKeyPrefix2Name bool                  `json:"batch_add_set_key_prefix_2_name"`
	Channel                   *model.Channel        `json:"channel"`
}

func getVertexArrayKeys(keys string) ([]string, error) {
	if keys == "" {
		return nil, nil
	}
	var keyArray []interface{}
	err := common.Unmarshal([]byte(keys), &keyArray)
	if err != nil {
		return nil, fmt.Errorf("批量添加 Vertex AI 必须使用标准的JsonArray格式，例如[{key1}, {key2}...]，请检查输入: %w", err)
	}
	cleanKeys := make([]string, 0, len(keyArray))
	for _, key := range keyArray {
		var keyStr string
		switch v := key.(type) {
		case string:
			keyStr = strings.TrimSpace(v)
		default:
			bytes, err := common.Marshal(v)
			if err != nil {
				return nil, fmt.Errorf("Vertex AI key JSON 编码失败: %w", err)
			}
			keyStr = string(bytes)
		}
		if keyStr != "" {
			cleanKeys = append(cleanKeys, keyStr)
		}
	}
	if len(cleanKeys) == 0 {
		return nil, fmt.Errorf("批量添加 Vertex AI 的 keys 不能为空")
	}
	return cleanKeys, nil
}

func AddChannel(c *gin.Context) {
	addChannelRequest := AddChannelRequest{}
	err := c.ShouldBindJSON(&addChannelRequest)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if ch := addChannelRequest.Channel; ch != nil && ch.Type == constant.ChannelTypeCline {
		settings := ch.GetOtherSettings()
		settings.ClineFreeModelManagedModels = nil
		settings.ClineModelGeneratedMappings = nil
		settings.ClineFreeModelPendingMappings = nil
		settings.UpstreamModelUpdateLastCheckTime = 0
		settings.UpstreamModelUpdateLastDetectedModels = nil
		settings.UpstreamModelUpdateLastRemovedModels = nil
		ch.SetOtherSettings(settings)
	}
	if ch := addChannelRequest.Channel; ch != nil && ch.Type == constant.ChannelTypeKilo {
		var authSettings struct {
			Anonymous *bool `json:"kilo_anonymous_enabled"`
		}
		if ch.OtherSettings != "" {
			if err := common.UnmarshalJsonStr(ch.OtherSettings, &authSettings); err != nil {
				common.ApiError(c, err)
				return
			}
		}
		settings := ch.GetOtherSettings()
		// Keep empty-key creation compatible, but never override an explicit choice.
		if authSettings.Anonymous == nil && strings.TrimSpace(ch.Key) == "" {
			settings.KiloAnonymousEnabled = true
		}
		ch.SetOtherSettings(settings)
		if settings.KiloAnonymousEnabled && addChannelRequest.Mode != "single" {
			common.ApiError(c, fmt.Errorf("Kilo 匿名模式仅支持单渠道创建"))
			return
		}
	}

	if ch := addChannelRequest.Channel; ch != nil && constant.IsKeyOptionalChannel(ch.Type) {
		ch.Key = strings.TrimSpace(ch.Key)
		if ch.Key == "" && addChannelRequest.Mode != "single" {
			common.ApiError(c, fmt.Errorf("无上游密钥时仅支持单渠道创建"))
			return
		}
	}
	// 使用统一的校验函数
	if err := validateChannel(addChannelRequest.Channel, true); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	if addChannelRequest.Channel.Type == constant.ChannelTypeCline {
		if _, err := normalizeClineChannelModels(addChannelRequest.Channel); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if c.GetInt("role") < common.RoleRootUser {
		otherSettings := addChannelRequest.Channel.GetOtherSettings()
		otherSettings.ConversationLogEnabled = false
		addChannelRequest.Channel.SetOtherSettings(otherSettings)
	}

	addChannelRequest.Channel.CreatedTime = common.GetTimestamp()
	keys := make([]string, 0)
	switch addChannelRequest.Mode {
	case "multi_to_single":
		addChannelRequest.Channel.ChannelInfo.IsMultiKey = true
		addChannelRequest.Channel.ChannelInfo.MultiKeyMode = addChannelRequest.MultiKeyMode
		if addChannelRequest.Channel.Type == constant.ChannelTypeVertexAi && addChannelRequest.Channel.GetOtherSettings().VertexKeyType != dto.VertexKeyTypeAPIKey {
			array, err := getVertexArrayKeys(addChannelRequest.Channel.Key)
			if err != nil {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": err.Error(),
				})
				return
			}
			addChannelRequest.Channel.ChannelInfo.MultiKeySize = len(array)
			addChannelRequest.Channel.Key = strings.Join(array, "\n")
		} else {
			cleanKeys := make([]string, 0)
			for _, key := range strings.Split(addChannelRequest.Channel.Key, "\n") {
				if key == "" {
					continue
				}
				key = strings.TrimSpace(key)
				if key == "" && constant.IsKeyOptionalChannel(addChannelRequest.Channel.Type) {
					continue
				}
				cleanKeys = append(cleanKeys, key)
			}
			addChannelRequest.Channel.ChannelInfo.MultiKeySize = len(cleanKeys)
			addChannelRequest.Channel.Key = strings.Join(cleanKeys, "\n")
		}
		keys = []string{addChannelRequest.Channel.Key}
	case "batch":
		if addChannelRequest.Channel.Type == constant.ChannelTypeVertexAi && addChannelRequest.Channel.GetOtherSettings().VertexKeyType != dto.VertexKeyTypeAPIKey {
			// multi json
			keys, err = getVertexArrayKeys(addChannelRequest.Channel.Key)
			if err != nil {
				c.JSON(http.StatusOK, gin.H{
					"success": false,
					"message": err.Error(),
				})
				return
			}
		} else {
			keys = strings.Split(addChannelRequest.Channel.Key, "\n")
		}
	case "single":
		keys = []string{addChannelRequest.Channel.Key}
	default:
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "不支持的添加模式",
		})
		return
	}

	channels := make([]model.Channel, 0, len(keys))
	for _, key := range keys {
		if constant.IsKeyOptionalChannel(addChannelRequest.Channel.Type) {
			key = strings.TrimSpace(key)
		}
		allowEmptyKey := constant.IsKeyOptionalChannel(addChannelRequest.Channel.Type) && addChannelRequest.Mode == "single"
		if key == "" && !allowEmptyKey && !(addChannelRequest.Channel.Type == constant.ChannelTypeKilo && addChannelRequest.Channel.GetOtherSettings().KiloAnonymousEnabled) {
			continue
		}
		localChannel := addChannelRequest.Channel
		localChannel.Key = key
		localChannel.DailySuccessCount = 0
		localChannel.DailySuccessDate = ""
		if addChannelRequest.BatchAddSetKeyPrefix2Name && len(keys) > 1 {
			keyPrefix := localChannel.Key
			if len(localChannel.Key) > 8 {
				keyPrefix = localChannel.Key[:8]
			}
			localChannel.Name = fmt.Sprintf("%s %s", localChannel.Name, keyPrefix)
		}
		channels = append(channels, *localChannel)
	}
	err = model.BatchInsertChannels(channels)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for i := range channels {
		if channels[i].Type == constant.ChannelTypeCline {
			syncClineModelsAfterSave(&channels[i])
		}
	}
	service.ResetProxyClientCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func DeleteChannel(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	channel := model.Channel{Id: id}
	err := channel.Delete()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	service.ResetChannelRPMState(id)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func DeleteDisabledChannel(c *gin.Context) {
	rows, channelIds, err := model.DeleteDisabledChannel()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	service.ResetChannelRPMStates(channelIds)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    rows,
	})
	return
}

type ChannelTag struct {
	Tag            string  `json:"tag"`
	NewTag         *string `json:"new_tag"`
	Priority       *int64  `json:"priority"`
	Weight         *uint   `json:"weight"`
	ModelMapping   *string `json:"model_mapping"`
	Models         *string `json:"models"`
	Groups         *string `json:"groups"`
	ParamOverride  *string `json:"param_override"`
	HeaderOverride *string `json:"header_override"`
}

func DisableTagChannels(c *gin.Context) {
	channelTag := ChannelTag{}
	err := c.ShouldBindJSON(&channelTag)
	if err != nil || channelTag.Tag == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "参数错误",
		})
		return
	}
	err = model.DisableChannelByTag(channelTag.Tag)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func EnableTagChannels(c *gin.Context) {
	channelTag := ChannelTag{}
	err := c.ShouldBindJSON(&channelTag)
	if err != nil || channelTag.Tag == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "参数错误",
		})
		return
	}
	err = model.EnableChannelByTag(channelTag.Tag)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

func EditTagChannels(c *gin.Context) {
	channelTag := ChannelTag{}
	err := c.ShouldBindJSON(&channelTag)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "参数错误",
		})
		return
	}
	if channelTag.Tag == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "tag不能为空",
		})
		return
	}
	if channelTag.ParamOverride != nil {
		trimmed := strings.TrimSpace(*channelTag.ParamOverride)
		if trimmed != "" && !json.Valid([]byte(trimmed)) {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "参数覆盖必须是合法的 JSON 格式",
			})
			return
		}
		channelTag.ParamOverride = common.GetPointer[string](trimmed)
	}
	if channelTag.HeaderOverride != nil {
		trimmed := strings.TrimSpace(*channelTag.HeaderOverride)
		if trimmed != "" && !json.Valid([]byte(trimmed)) {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "请求头覆盖必须是合法的 JSON 格式",
			})
			return
		}
		channelTag.HeaderOverride = common.GetPointer[string](trimmed)
	}
	err = model.EditChannelByTag(channelTag.Tag, channelTag.NewTag, channelTag.ModelMapping, channelTag.Models, channelTag.Groups, channelTag.Priority, channelTag.Weight, channelTag.ParamOverride, channelTag.HeaderOverride)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
	return
}

type ChannelBatch struct {
	Ids []int   `json:"ids"`
	Tag *string `json:"tag"`
}

func DeleteChannelBatch(c *gin.Context) {
	channelBatch := ChannelBatch{}
	err := c.ShouldBindJSON(&channelBatch)
	if err != nil || len(channelBatch.Ids) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "参数错误",
		})
		return
	}
	err = model.BatchDeleteChannels(channelBatch.Ids)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	service.ResetChannelRPMStates(channelBatch.Ids)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    len(channelBatch.Ids),
	})
	return
}

type PatchChannel struct {
	model.Channel
	ClearKey     bool    `json:"clear_key"`
	MultiKeyMode *string `json:"multi_key_mode"`
	KeyMode      *string `json:"key_mode"` // 多key模式下密钥覆盖或者追加
}

func UpdateChannel(c *gin.Context) {
	channel := PatchChannel{}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	err = common.Unmarshal(body, &channel)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	retryTimesProvided := false
	dailySuccessLimitProvided := false
	rawBody := map[string]json.RawMessage{}
	if err := common.Unmarshal(body, &rawBody); err == nil {
		_, retryTimesProvided = rawBody["retry_times"]
		_, dailySuccessLimitProvided = rawBody["daily_success_limit"]
	}
	requestedRetryTimes := channel.RetryTimes
	requestedDailySuccessLimit := channel.DailySuccessLimit

	// 使用统一的校验函数
	if err := validateChannel(&channel.Channel, false); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	// Preserve existing ChannelInfo to ensure multi-key channels keep correct state even if the client does not send ChannelInfo in the request.
	originChannel, err := model.GetChannelById(channel.Id, true)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	effectiveType := channel.Type
	if _, provided := rawBody["type"]; !provided {
		effectiveType = originChannel.Type
	}
	if effectiveType == constant.ChannelTypeBilibiliWeb {
		if _, provided := rawBody["settings"]; !provided {
			channel.OtherSettings = originChannel.OtherSettings
		}
		if err := validateBilibiliWebSettings(channel.OtherSettings); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if channel.ClearKey && (!constant.IsKeyOptionalChannel(effectiveType) || originChannel.ChannelInfo.IsMultiKey || strings.TrimSpace(channel.Key) != "") {
		common.ApiError(c, fmt.Errorf("仅支持可选密钥的单密钥渠道清除密钥，且不能同时设置新密钥"))
		return
	}
	if constant.IsKeyOptionalChannel(effectiveType) {
		channel.Type = effectiveType
		channel.Key = strings.TrimSpace(channel.Key)
		if originChannel.ChannelInfo.IsMultiKey && channel.Key != "" {
			keys := make([]string, 0)
			for _, key := range strings.Split(channel.Key, "\n") {
				if key = strings.TrimSpace(key); key != "" {
					keys = append(keys, key)
				}
			}
			channel.Key = strings.Join(keys, "\n")
		}
	}
	if (effectiveType == constant.ChannelTypeBilibili || effectiveType == constant.ChannelTypeBilibiliWeb) && channel.BaseURL != nil {
		if err := bilibili.ValidateBaseURL(channel.GetBaseURL()); err != nil {
			common.ApiError(c, err)
			return
		}
		channel.BaseURL = common.GetPointer(bilibili.NormalizeBaseURL(channel.GetBaseURL()))
	}
	if constant.IsSelfHostedChannel(effectiveType) {
		channel.Type = effectiveType
		if channel.BaseURL == nil {
			channel.BaseURL = originChannel.BaseURL
		}
		if err := selfhost.ValidateBaseURL(channel.GetBaseURL()); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	// Always copy the original ChannelInfo so that fields like IsMultiKey and MultiKeySize are retained.
	channel.ChannelInfo = originChannel.ChannelInfo
	clineSyncNeeded := false
	if _, provided := rawBody["type"]; !provided && originChannel.Type == constant.ChannelTypeCline {
		channel.Type = originChannel.Type
	}
	if channel.Type == constant.ChannelTypeCline {
		// Partial API edits must preserve connection details and an explicitly
		// disabled sync switch when their fields are omitted.
		if _, provided := rawBody["settings"]; !provided {
			channel.OtherSettings = originChannel.OtherSettings
		}
		if channel.BaseURL == nil {
			channel.BaseURL = originChannel.BaseURL
		}
		channel.BaseURL = common.GetPointer(cline.NormalizeBaseURL(channel.GetBaseURL()))
		if _, provided := rawBody["models"]; !provided {
			channel.Models = originChannel.Models
		}
		if _, provided := rawBody["model_mapping"]; !provided {
			channel.ModelMapping = originChannel.ModelMapping
		}
		if channel.Setting == nil {
			channel.Setting = originChannel.Setting
		}
		if channel.HeaderOverride == nil {
			channel.HeaderOverride = originChannel.HeaderOverride
		}
		if _, provided := rawBody["status"]; !provided {
			channel.Status = originChannel.Status
		}
		settings := channel.GetOtherSettings()
		originalSettings := originChannel.GetOtherSettings()
		settings.ClineFreeModelManagedModels = originalSettings.ClineFreeModelManagedModels
		settings.ClineModelGeneratedMappings = originalSettings.ClineModelGeneratedMappings
		settings.ClineFreeModelPendingMappings = originalSettings.ClineFreeModelPendingMappings
		settings.UpstreamModelUpdateLastDetectedModels = originalSettings.UpstreamModelUpdateLastDetectedModels
		settings.UpstreamModelUpdateLastRemovedModels = originalSettings.UpstreamModelUpdateLastRemovedModels
		settings.UpstreamModelUpdateLastCheckTime = originalSettings.UpstreamModelUpdateLastCheckTime
		clineSyncNeeded = originChannel.Type != constant.ChannelTypeCline ||
			!originalSettings.ShouldSyncClineFreeModels() ||
			originChannel.Status != channel.Status ||
			cline.NormalizeBaseURL(originChannel.GetBaseURL()) != channel.GetBaseURL() ||
			(channel.Key != "" && channel.Key != originChannel.Key) ||
			channel.GetSetting().Proxy != originChannel.GetSetting().Proxy ||
			!reflect.DeepEqual(channel.HeaderOverride, originChannel.HeaderOverride) ||
			settings.CustomModelListURL != originalSettings.CustomModelListURL
		if clineSyncNeeded || settings.ShouldSyncClineFreeModels() != originalSettings.ShouldSyncClineFreeModels() {
			settings.ClineFreeModelPendingMappings = nil
			settings.UpstreamModelUpdateLastCheckTime = 0
			settings.UpstreamModelUpdateLastDetectedModels = nil
			settings.UpstreamModelUpdateLastRemovedModels = nil
		}
		channel.SetOtherSettings(settings)
		modelsChanged, err := normalizeClineChannelModels(&channel.Channel)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		clineSyncNeeded = clineSyncNeeded || modelsChanged
	}
	if channel.Type == constant.ChannelTypeKilo {
		settings := channel.GetOtherSettings()
		if settings.KiloAnonymousEnabled && originChannel.ChannelInfo.IsMultiKey {
			common.ApiError(c, fmt.Errorf("Kilo 匿名模式仅支持单渠道"))
			return
		}
		if !settings.KiloAnonymousEnabled && strings.TrimSpace(channel.Key) == "" && strings.TrimSpace(originChannel.Key) == "" {
			common.ApiError(c, fmt.Errorf("Kilo 密钥模式需要填写密钥"))
			return
		}
		// Model management state is maintained by the backend, not a stale edit form.
		originSettings := originChannel.GetOtherSettings()
		settings.KiloFreeModelManagedModels = originSettings.KiloFreeModelManagedModels
		settings.KiloFreeModelGeneratedMappings = originSettings.KiloFreeModelGeneratedMappings
		settings.KiloFreeModelPendingMappings = originSettings.KiloFreeModelPendingMappings
		settings.UpstreamModelUpdateLastDetectedModels = originSettings.UpstreamModelUpdateLastDetectedModels
		settings.UpstreamModelUpdateLastRemovedModels = originSettings.UpstreamModelUpdateLastRemovedModels
		settings.UpstreamModelUpdateLastCheckTime = originSettings.UpstreamModelUpdateLastCheckTime
		if settings.KiloFreeModelSyncEnabled != originSettings.KiloFreeModelSyncEnabled || settings.KiloFreeModelNameSimplificationEnabled != originSettings.KiloFreeModelNameSimplificationEnabled {
			settings.KiloFreeModelPendingMappings = nil
			settings.UpstreamModelUpdateLastDetectedModels = nil
			settings.UpstreamModelUpdateLastRemovedModels = nil
			settings.UpstreamModelUpdateLastCheckTime = 0
		}
		channel.SetOtherSettings(settings)
	}
	channel.DailySuccessCount = originChannel.DailySuccessCount
	if channel.Type == constant.ChannelTypeOpenCode {
		settings := channel.GetOtherSettings()
		originSettings := originChannel.GetOtherSettings()
		settings.UpstreamModelUpdateLastDetectedModels = originSettings.UpstreamModelUpdateLastDetectedModels
		settings.UpstreamModelUpdateLastRemovedModels = originSettings.UpstreamModelUpdateLastRemovedModels
		settings.UpstreamModelUpdateLastCheckTime = originSettings.UpstreamModelUpdateLastCheckTime
		if channel.Type != originChannel.Type || settings.OpenCodeFreeModelSyncEnabled != originSettings.OpenCodeFreeModelSyncEnabled {
			settings.UpstreamModelUpdateLastDetectedModels = nil
			settings.UpstreamModelUpdateLastRemovedModels = nil
			settings.UpstreamModelUpdateLastCheckTime = 0
		}
		channel.SetOtherSettings(settings)
	}
	channel.DailySuccessDate = originChannel.DailySuccessDate
	if c.GetInt("role") < common.RoleRootUser {
		otherSettings := channel.GetOtherSettings()
		originOtherSettings := originChannel.GetOtherSettings()
		otherSettings.ConversationLogEnabled = originOtherSettings.ConversationLogEnabled
		channel.SetOtherSettings(otherSettings)
	}

	// If the request explicitly specifies a new MultiKeyMode, apply it on top of the original info.
	if channel.MultiKeyMode != nil && *channel.MultiKeyMode != "" {
		channel.ChannelInfo.MultiKeyMode = constant.MultiKeyMode(*channel.MultiKeyMode)
	}

	// 处理多key模式下的密钥追加/覆盖逻辑
	if channel.KeyMode != nil && channel.ChannelInfo.IsMultiKey {
		switch *channel.KeyMode {
		case "append":
			// 追加模式：将新密钥添加到现有密钥列表
			if originChannel.Key != "" {
				var newKeys []string
				var existingKeys []string

				// 解析现有密钥
				if strings.HasPrefix(strings.TrimSpace(originChannel.Key), "[") {
					// JSON数组格式
					var arr []json.RawMessage
					if err := common.Unmarshal([]byte(strings.TrimSpace(originChannel.Key)), &arr); err == nil {
						existingKeys = make([]string, len(arr))
						for i, v := range arr {
							existingKeys[i] = string(v)
						}
					}
				} else {
					// 换行分隔格式
					existingKeys = strings.Split(strings.Trim(originChannel.Key, "\n"), "\n")
				}

				// 处理 Vertex AI 的特殊情况
				if channel.Type == constant.ChannelTypeVertexAi && channel.GetOtherSettings().VertexKeyType != dto.VertexKeyTypeAPIKey {
					// 尝试解析新密钥为JSON数组
					if strings.HasPrefix(strings.TrimSpace(channel.Key), "[") {
						array, err := getVertexArrayKeys(channel.Key)
						if err != nil {
							c.JSON(http.StatusOK, gin.H{
								"success": false,
								"message": "追加密钥解析失败: " + err.Error(),
							})
							return
						}
						newKeys = array
					} else {
						// 单个JSON密钥
						newKeys = []string{channel.Key}
					}
				} else {
					// 普通渠道的处理
					inputKeys := strings.Split(channel.Key, "\n")
					for _, key := range inputKeys {
						key = strings.TrimSpace(key)
						if key != "" {
							newKeys = append(newKeys, key)
						}
					}
				}

				seen := make(map[string]struct{}, len(existingKeys)+len(newKeys))
				for _, key := range existingKeys {
					normalized := strings.TrimSpace(key)
					if normalized == "" {
						continue
					}
					seen[normalized] = struct{}{}
				}
				dedupedNewKeys := make([]string, 0, len(newKeys))
				for _, key := range newKeys {
					normalized := strings.TrimSpace(key)
					if normalized == "" {
						continue
					}
					if _, ok := seen[normalized]; ok {
						continue
					}
					seen[normalized] = struct{}{}
					dedupedNewKeys = append(dedupedNewKeys, normalized)
				}

				allKeys := append(existingKeys, dedupedNewKeys...)
				channel.Key = strings.Join(allKeys, "\n")
			}
		case "replace":
			// 覆盖模式：直接使用新密钥（默认行为，不需要特殊处理）
		}
	}
	err = channel.UpdateWithKeyClear(channel.ClearKey)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if clineSyncNeeded {
		syncClineModelsAfterSave(&channel.Channel)
	}
	if retryTimesProvided {
		if err := model.UpdateChannelRetryTimes(channel.Id, requestedRetryTimes); err != nil {
			common.ApiError(c, err)
			return
		}
		channel.RetryTimes = requestedRetryTimes
	}
	if dailySuccessLimitProvided {
		if err := model.UpdateChannelDailySuccessLimit(channel.Id, requestedDailySuccessLimit); err != nil {
			common.ApiError(c, err)
			return
		}
		channel.DailySuccessLimit = requestedDailySuccessLimit
	}
	model.InitChannelCache()
	service.ResetChannelRPMState(channel.Id)
	service.ResetProxyClientCache()
	channel.Key = ""
	clearChannelInfo(&channel.Channel)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    channel,
	})
	return
}

func FetchModels(c *gin.Context) {
	var req struct {
		OpenCodeFreeOnly   bool              `json:"opencode_free_only"`
		ClineFreeOnly      *bool             `json:"cline_free_only"`
		KiloFreeOnly       bool              `json:"kilo_free_only"`
		KiloAnonymous      *bool             `json:"kilo_anonymous_enabled"`
		BaseURL            string            `json:"base_url"`
		Type               int               `json:"type"`
		Key                string            `json:"key"`
		HeaderOverride     string            `json:"header_override"`
		CustomModelListURL string            `json:"custom_model_list_url"`
		VertexKeyType      dto.VertexKeyType `json:"vertex_key_type"`
		AwsKeyType         dto.AwsKeyType    `json:"aws_key_type"`
		Other              string            `json:"other"`
		Proxy              string            `json:"proxy"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request",
		})
		return
	}

	baseURL := req.BaseURL
	if baseURL == "" {
		if req.Type < 0 || req.Type >= len(constant.ChannelBaseURLs) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Invalid channel type"})
			return
		}
		baseURL = constant.ChannelBaseURLs[req.Type]
	}

	// Service account JSON may contain formatted newlines. Other channel keys
	// retain the existing first-line behavior used by the creation form.
	key := normalizeFetchModelsKey(req.Type, req.VertexKeyType, req.Key)
	kiloAnonymous := req.Type == constant.ChannelTypeKilo && strings.TrimSpace(key) == ""
	if req.KiloAnonymous != nil {
		kiloAnonymous = *req.KiloAnonymous
	}
	if req.Type == constant.ChannelTypeKilo && !kiloAnonymous && strings.TrimSpace(key) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Kilo 密钥模式需要填写密钥"})
		return
	}

	channel := &model.Channel{
		Type:  req.Type,
		Key:   key,
		Other: req.Other,
	}
	channel.SetSetting(dto.ChannelSettings{Proxy: strings.TrimSpace(req.Proxy)})
	channel.SetOtherSettings(dto.ChannelOtherSettings{
		OpenCodeFreeModelSyncEnabled: req.OpenCodeFreeOnly,
		ClineFreeModelSyncEnabled:    req.ClineFreeOnly,
		KiloFreeModelSyncEnabled:     req.KiloFreeOnly,
		KiloAnonymousEnabled:         kiloAnonymous,
		VertexKeyType:                req.VertexKeyType,
		AwsKeyType:                   req.AwsKeyType,
		CustomModelListURL:           req.CustomModelListURL,
	})
	if req.HeaderOverride != "" {
		channel.HeaderOverride = common.GetPointer(req.HeaderOverride)
	}

	models, err := fetchChannelModelIDsWithKeyContext(c.Request.Context(), channel, baseURL, key, req.CustomModelListURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    models,
	})
}

func normalizeFetchModelsKey(channelType int, vertexKeyType dto.VertexKeyType, rawKey string) string {
	key := strings.TrimSpace(rawKey)
	if channelType != constant.ChannelTypeVertexAi || vertexKeyType == dto.VertexKeyTypeAPIKey {
		return strings.Split(key, "\n")[0]
	}
	return key
}

func BatchSetChannelTag(c *gin.Context) {
	channelBatch := ChannelBatch{}
	err := c.ShouldBindJSON(&channelBatch)
	if err != nil || len(channelBatch.Ids) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "参数错误",
		})
		return
	}
	err = model.BatchSetChannelTag(channelBatch.Ids, channelBatch.Tag)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.InitChannelCache()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    len(channelBatch.Ids),
	})
	return
}

func GetTagModels(c *gin.Context) {
	tag := c.Query("tag")
	if tag == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "tag不能为空",
		})
		return
	}

	channels, err := model.GetChannelsByTag(tag, false, false) // idSort=false, selectAll=false
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	var longestModels string
	maxLength := 0

	// Find the longest models string among all channels with the given tag
	for _, channel := range channels {
		if channel.Models != "" {
			currentModels := strings.Split(channel.Models, ",")
			if len(currentModels) > maxLength {
				maxLength = len(currentModels)
				longestModels = channel.Models
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    longestModels,
	})
	return
}

// CopyChannel handles cloning an existing channel with its key.
// POST /api/channel/copy/:id
// Optional query params:
//
//	suffix         - string appended to the original name (default "_复制")
//	reset_balance  - bool, when true will reset balance & used_quota to 0 (default true)
func CopyChannel(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "invalid id"})
		return
	}

	suffix := c.DefaultQuery("suffix", "_复制")
	resetBalance := true
	if rbStr := c.DefaultQuery("reset_balance", "true"); rbStr != "" {
		if v, err := strconv.ParseBool(rbStr); err == nil {
			resetBalance = v
		}
	}

	// fetch original channel with key
	origin, err := model.GetChannelById(id, true)
	if err != nil {
		common.SysError("failed to get channel by id: " + err.Error())
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "获取渠道信息失败，请稍后重试"})
		return
	}

	// clone channel
	clone := *origin // shallow copy is sufficient as we will overwrite primitives
	clone.Id = 0     // let DB auto-generate
	clone.CreatedTime = common.GetTimestamp()
	clone.Name = origin.Name + suffix
	clone.TestTime = 0
	clone.ResponseTime = 0
	clone.DailySuccessCount = 0
	clone.DailySuccessDate = ""
	if resetBalance {
		clone.Balance = 0
		clone.UsedQuota = 0
	}

	// insert
	if clone.Type == constant.ChannelTypeCline {
		if _, err := normalizeClineChannelModels(&clone); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	clones := []model.Channel{clone}
	if err := model.BatchInsertChannels(clones); err != nil {
		common.SysError("failed to clone channel: " + err.Error())
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "复制渠道失败，请稍后重试"})
		return
	}
	clone = clones[0]
	if clone.Type == constant.ChannelTypeCline {
		syncClineModelsAfterSave(&clone)
	}
	model.InitChannelCache()
	// success
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{"id": clone.Id}})
}

// MultiKeyManageRequest represents the request for multi-key management operations
type MultiKeyManageRequest struct {
	ChannelId int    `json:"channel_id"`
	Action    string `json:"action"`              // "disable_key", "enable_key", "delete_key", "delete_disabled_keys", "get_key_status"
	KeyIndex  *int   `json:"key_index,omitempty"` // for disable_key, enable_key, and delete_key actions
	Page      int    `json:"page,omitempty"`      // for get_key_status pagination
	PageSize  int    `json:"page_size,omitempty"` // for get_key_status pagination
	Status    *int   `json:"status,omitempty"`    // for get_key_status filtering: 1=enabled, 2=manual_disabled, 3=auto_disabled, nil=all
}

// MultiKeyStatusResponse represents the response for key status query
type MultiKeyStatusResponse struct {
	Keys       []KeyStatus `json:"keys"`
	Total      int         `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	TotalPages int         `json:"total_pages"`
	// Statistics
	EnabledCount        int `json:"enabled_count"`
	ManualDisabledCount int `json:"manual_disabled_count"`
	AutoDisabledCount   int `json:"auto_disabled_count"`
}

type KeyStatus struct {
	Index        int    `json:"index"`
	Status       int    `json:"status"` // 1: enabled, 2: disabled
	DisabledTime int64  `json:"disabled_time,omitempty"`
	Reason       string `json:"reason,omitempty"`
	KeyPreview   string `json:"key_preview"` // first 10 chars of key for identification
}

// ManageMultiKeys handles multi-key management operations
func ManageMultiKeys(c *gin.Context) {
	request := MultiKeyManageRequest{}
	err := c.ShouldBindJSON(&request)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	channel, err := model.GetChannelById(request.ChannelId, true)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "渠道不存在",
		})
		return
	}

	if !channel.ChannelInfo.IsMultiKey {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "该渠道不是多密钥模式",
		})
		return
	}

	lock := model.GetChannelPollingLock(channel.Id)
	lock.Lock()
	defer lock.Unlock()

	switch request.Action {
	case "get_key_status":
		keys := channel.GetKeys()

		// Default pagination parameters
		page := request.Page
		pageSize := request.PageSize
		if page <= 0 {
			page = 1
		}
		if pageSize <= 0 {
			pageSize = 50 // Default page size
		}

		// Statistics for all keys (unchanged by filtering)
		var enabledCount, manualDisabledCount, autoDisabledCount int

		// Build all key status data first
		var allKeyStatusList []KeyStatus
		for i, key := range keys {
			status := 1 // default enabled
			var disabledTime int64
			var reason string

			if channel.ChannelInfo.MultiKeyStatusList != nil {
				if s, exists := channel.ChannelInfo.MultiKeyStatusList[i]; exists {
					status = s
				}
			}

			// Count for statistics (all keys)
			switch status {
			case 1:
				enabledCount++
			case 2:
				manualDisabledCount++
			case 3:
				autoDisabledCount++
			}

			if status != 1 {
				if channel.ChannelInfo.MultiKeyDisabledTime != nil {
					disabledTime = channel.ChannelInfo.MultiKeyDisabledTime[i]
				}
				if channel.ChannelInfo.MultiKeyDisabledReason != nil {
					reason = channel.ChannelInfo.MultiKeyDisabledReason[i]
				}
			}

			// Create key preview (first 10 chars)
			keyPreview := key
			if len(key) > 10 {
				keyPreview = key[:10] + "..."
			}

			allKeyStatusList = append(allKeyStatusList, KeyStatus{
				Index:        i,
				Status:       status,
				DisabledTime: disabledTime,
				Reason:       reason,
				KeyPreview:   keyPreview,
			})
		}

		// Apply status filter if specified
		var filteredKeyStatusList []KeyStatus
		if request.Status != nil {
			for _, keyStatus := range allKeyStatusList {
				if keyStatus.Status == *request.Status {
					filteredKeyStatusList = append(filteredKeyStatusList, keyStatus)
				}
			}
		} else {
			filteredKeyStatusList = allKeyStatusList
		}

		// Calculate pagination based on filtered results
		filteredTotal := len(filteredKeyStatusList)
		totalPages := (filteredTotal + pageSize - 1) / pageSize
		if totalPages == 0 {
			totalPages = 1
		}
		if page > totalPages {
			page = totalPages
		}

		// Calculate range for current page
		start := (page - 1) * pageSize
		end := start + pageSize
		if end > filteredTotal {
			end = filteredTotal
		}

		// Get the page data
		var pageKeyStatusList []KeyStatus
		if start < filteredTotal {
			pageKeyStatusList = filteredKeyStatusList[start:end]
		}

		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "",
			"data": MultiKeyStatusResponse{
				Keys:                pageKeyStatusList,
				Total:               filteredTotal, // Total of filtered results
				Page:                page,
				PageSize:            pageSize,
				TotalPages:          totalPages,
				EnabledCount:        enabledCount,        // Overall statistics
				ManualDisabledCount: manualDisabledCount, // Overall statistics
				AutoDisabledCount:   autoDisabledCount,   // Overall statistics
			},
		})
		return

	case "disable_key":
		if request.KeyIndex == nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "未指定要禁用的密钥索引",
			})
			return
		}

		keyIndex := *request.KeyIndex
		if keyIndex < 0 || keyIndex >= channel.ChannelInfo.MultiKeySize {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "密钥索引超出范围",
			})
			return
		}

		if channel.ChannelInfo.MultiKeyStatusList == nil {
			channel.ChannelInfo.MultiKeyStatusList = make(map[int]int)
		}
		if channel.ChannelInfo.MultiKeyDisabledTime == nil {
			channel.ChannelInfo.MultiKeyDisabledTime = make(map[int]int64)
		}
		if channel.ChannelInfo.MultiKeyDisabledReason == nil {
			channel.ChannelInfo.MultiKeyDisabledReason = make(map[int]string)
		}

		channel.ChannelInfo.MultiKeyStatusList[keyIndex] = 2 // disabled

		err = channel.Update()
		if err != nil {
			common.ApiError(c, err)
			return
		}

		model.InitChannelCache()
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "密钥已禁用",
		})
		return

	case "enable_key":
		if request.KeyIndex == nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "未指定要启用的密钥索引",
			})
			return
		}

		keyIndex := *request.KeyIndex
		if keyIndex < 0 || keyIndex >= channel.ChannelInfo.MultiKeySize {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "密钥索引超出范围",
			})
			return
		}

		// 从状态列表中删除该密钥的记录，使其回到默认启用状态
		if channel.ChannelInfo.MultiKeyStatusList != nil {
			delete(channel.ChannelInfo.MultiKeyStatusList, keyIndex)
		}
		if channel.ChannelInfo.MultiKeyDisabledTime != nil {
			delete(channel.ChannelInfo.MultiKeyDisabledTime, keyIndex)
		}
		if channel.ChannelInfo.MultiKeyDisabledReason != nil {
			delete(channel.ChannelInfo.MultiKeyDisabledReason, keyIndex)
		}

		err = channel.Update()
		if err != nil {
			common.ApiError(c, err)
			return
		}

		model.InitChannelCache()
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "密钥已启用",
		})
		return

	case "enable_all_keys":
		// 清空所有禁用状态，使所有密钥回到默认启用状态
		var enabledCount int
		if channel.ChannelInfo.MultiKeyStatusList != nil {
			enabledCount = len(channel.ChannelInfo.MultiKeyStatusList)
		}

		channel.ChannelInfo.MultiKeyStatusList = make(map[int]int)
		channel.ChannelInfo.MultiKeyDisabledTime = make(map[int]int64)
		channel.ChannelInfo.MultiKeyDisabledReason = make(map[int]string)

		err = channel.Update()
		if err != nil {
			common.ApiError(c, err)
			return
		}

		model.InitChannelCache()
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": fmt.Sprintf("已启用 %d 个密钥", enabledCount),
		})
		return

	case "disable_all_keys":
		// 禁用所有启用的密钥
		if channel.ChannelInfo.MultiKeyStatusList == nil {
			channel.ChannelInfo.MultiKeyStatusList = make(map[int]int)
		}
		if channel.ChannelInfo.MultiKeyDisabledTime == nil {
			channel.ChannelInfo.MultiKeyDisabledTime = make(map[int]int64)
		}
		if channel.ChannelInfo.MultiKeyDisabledReason == nil {
			channel.ChannelInfo.MultiKeyDisabledReason = make(map[int]string)
		}

		var disabledCount int
		for i := 0; i < channel.ChannelInfo.MultiKeySize; i++ {
			status := 1 // default enabled
			if s, exists := channel.ChannelInfo.MultiKeyStatusList[i]; exists {
				status = s
			}

			// 只禁用当前启用的密钥
			if status == 1 {
				channel.ChannelInfo.MultiKeyStatusList[i] = 2 // disabled
				disabledCount++
			}
		}

		if disabledCount == 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "没有可禁用的密钥",
			})
			return
		}

		err = channel.Update()
		if err != nil {
			common.ApiError(c, err)
			return
		}

		model.InitChannelCache()
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": fmt.Sprintf("已禁用 %d 个密钥", disabledCount),
		})
		return

	case "delete_key":
		if request.KeyIndex == nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "未指定要删除的密钥索引",
			})
			return
		}

		keyIndex := *request.KeyIndex
		if keyIndex < 0 || keyIndex >= channel.ChannelInfo.MultiKeySize {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "密钥索引超出范围",
			})
			return
		}

		keys := channel.GetKeys()
		var remainingKeys []string
		var newStatusList = make(map[int]int)
		var newDisabledTime = make(map[int]int64)
		var newDisabledReason = make(map[int]string)

		newIndex := 0
		for i, key := range keys {
			// 跳过要删除的密钥
			if i == keyIndex {
				continue
			}

			remainingKeys = append(remainingKeys, key)

			// 保留其他密钥的状态信息，重新索引
			if channel.ChannelInfo.MultiKeyStatusList != nil {
				if status, exists := channel.ChannelInfo.MultiKeyStatusList[i]; exists && status != 1 {
					newStatusList[newIndex] = status
				}
			}
			if channel.ChannelInfo.MultiKeyDisabledTime != nil {
				if t, exists := channel.ChannelInfo.MultiKeyDisabledTime[i]; exists {
					newDisabledTime[newIndex] = t
				}
			}
			if channel.ChannelInfo.MultiKeyDisabledReason != nil {
				if r, exists := channel.ChannelInfo.MultiKeyDisabledReason[i]; exists {
					newDisabledReason[newIndex] = r
				}
			}
			newIndex++
		}

		if len(remainingKeys) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "不能删除最后一个密钥",
			})
			return
		}

		// Update channel with remaining keys
		channel.Key = strings.Join(remainingKeys, "\n")
		channel.ChannelInfo.MultiKeySize = len(remainingKeys)
		channel.ChannelInfo.MultiKeyStatusList = newStatusList
		channel.ChannelInfo.MultiKeyDisabledTime = newDisabledTime
		channel.ChannelInfo.MultiKeyDisabledReason = newDisabledReason

		err = channel.Update()
		if err != nil {
			common.ApiError(c, err)
			return
		}

		model.InitChannelCache()
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": "密钥已删除",
		})
		return

	case "delete_disabled_keys":
		keys := channel.GetKeys()
		var remainingKeys []string
		var deletedCount int
		var newStatusList = make(map[int]int)
		var newDisabledTime = make(map[int]int64)
		var newDisabledReason = make(map[int]string)

		newIndex := 0
		for i, key := range keys {
			status := 1 // default enabled
			if channel.ChannelInfo.MultiKeyStatusList != nil {
				if s, exists := channel.ChannelInfo.MultiKeyStatusList[i]; exists {
					status = s
				}
			}

			// 只删除自动禁用（status == 3）的密钥，保留启用（status == 1）和手动禁用（status == 2）的密钥
			if status == 3 {
				deletedCount++
			} else {
				remainingKeys = append(remainingKeys, key)
				// 保留非自动禁用密钥的状态信息，重新索引
				if status != 1 {
					newStatusList[newIndex] = status
					if channel.ChannelInfo.MultiKeyDisabledTime != nil {
						if t, exists := channel.ChannelInfo.MultiKeyDisabledTime[i]; exists {
							newDisabledTime[newIndex] = t
						}
					}
					if channel.ChannelInfo.MultiKeyDisabledReason != nil {
						if r, exists := channel.ChannelInfo.MultiKeyDisabledReason[i]; exists {
							newDisabledReason[newIndex] = r
						}
					}
				}
				newIndex++
			}
		}

		if deletedCount == 0 {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "没有需要删除的自动禁用密钥",
			})
			return
		}

		// Update channel with remaining keys
		channel.Key = strings.Join(remainingKeys, "\n")
		channel.ChannelInfo.MultiKeySize = len(remainingKeys)
		channel.ChannelInfo.MultiKeyStatusList = newStatusList
		channel.ChannelInfo.MultiKeyDisabledTime = newDisabledTime
		channel.ChannelInfo.MultiKeyDisabledReason = newDisabledReason

		err = channel.Update()
		if err != nil {
			common.ApiError(c, err)
			return
		}

		model.InitChannelCache()
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": fmt.Sprintf("已删除 %d 个自动禁用的密钥", deletedCount),
			"data":    deletedCount,
		})
		return

	default:
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "不支持的操作",
		})
		return
	}
}

// OllamaPullModel 拉取 Ollama 模型
func OllamaPullModel(c *gin.Context) {
	var req struct {
		ChannelID int    `json:"channel_id"`
		ModelName string `json:"model_name"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request parameters",
		})
		return
	}

	if req.ChannelID == 0 || req.ModelName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Channel ID and model name are required",
		})
		return
	}

	// 获取渠道信息
	channel, err := model.GetChannelById(req.ChannelID, true)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Channel not found",
		})
		return
	}

	// 检查是否是 Ollama 渠道
	if channel.Type != constant.ChannelTypeOllama {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "This operation is only supported for Ollama channels",
		})
		return
	}

	baseURL := constant.ChannelBaseURLs[channel.Type]
	if channel.GetBaseURL() != "" {
		baseURL = channel.GetBaseURL()
	}

	key := strings.Split(channel.Key, "\n")[0]
	err = ollama.PullOllamaModel(baseURL, key, req.ModelName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": fmt.Sprintf("Failed to pull model: %s", err.Error()),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": fmt.Sprintf("Model %s pulled successfully", req.ModelName),
	})
}

// OllamaPullModelStream 流式拉取 Ollama 模型
func OllamaPullModelStream(c *gin.Context) {
	var req struct {
		ChannelID int    `json:"channel_id"`
		ModelName string `json:"model_name"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request parameters",
		})
		return
	}

	if req.ChannelID == 0 || req.ModelName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Channel ID and model name are required",
		})
		return
	}

	// 获取渠道信息
	channel, err := model.GetChannelById(req.ChannelID, true)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Channel not found",
		})
		return
	}

	// 检查是否是 Ollama 渠道
	if channel.Type != constant.ChannelTypeOllama {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "This operation is only supported for Ollama channels",
		})
		return
	}

	baseURL := constant.ChannelBaseURLs[channel.Type]
	if channel.GetBaseURL() != "" {
		baseURL = channel.GetBaseURL()
	}

	// 设置 SSE 头部
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Access-Control-Allow-Origin", "*")

	key := strings.Split(channel.Key, "\n")[0]

	// 创建进度回调函数
	progressCallback := func(progress ollama.OllamaPullResponse) {
		data, _ := common.Marshal(progress)
		fmt.Fprintf(c.Writer, "data: %s\n\n", string(data))
		c.Writer.Flush()
	}

	// 执行拉取
	err = ollama.PullOllamaModelStream(baseURL, key, req.ModelName, progressCallback)

	if err != nil {
		errorData, _ := common.Marshal(gin.H{
			"error": err.Error(),
		})
		fmt.Fprintf(c.Writer, "data: %s\n\n", string(errorData))
	} else {
		successData, _ := common.Marshal(gin.H{
			"message": fmt.Sprintf("Model %s pulled successfully", req.ModelName),
		})
		fmt.Fprintf(c.Writer, "data: %s\n\n", string(successData))
	}

	// 发送结束标志
	fmt.Fprintf(c.Writer, "data: [DONE]\n\n")
	c.Writer.Flush()
}

// OllamaDeleteModel 删除 Ollama 模型
func OllamaDeleteModel(c *gin.Context) {
	var req struct {
		ChannelID int    `json:"channel_id"`
		ModelName string `json:"model_name"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid request parameters",
		})
		return
	}

	if req.ChannelID == 0 || req.ModelName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Channel ID and model name are required",
		})
		return
	}

	// 获取渠道信息
	channel, err := model.GetChannelById(req.ChannelID, true)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Channel not found",
		})
		return
	}

	// 检查是否是 Ollama 渠道
	if channel.Type != constant.ChannelTypeOllama {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "This operation is only supported for Ollama channels",
		})
		return
	}

	baseURL := constant.ChannelBaseURLs[channel.Type]
	if channel.GetBaseURL() != "" {
		baseURL = channel.GetBaseURL()
	}

	key := strings.Split(channel.Key, "\n")[0]
	err = ollama.DeleteOllamaModel(baseURL, key, req.ModelName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": fmt.Sprintf("Failed to delete model: %s", err.Error()),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": fmt.Sprintf("Model %s deleted successfully", req.ModelName),
	})
}

// OllamaVersion 获取 Ollama 服务版本信息
func OllamaVersion(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Invalid channel id",
		})
		return
	}

	channel, err := model.GetChannelById(id, true)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Channel not found",
		})
		return
	}

	if channel.Type != constant.ChannelTypeOllama {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "This operation is only supported for Ollama channels",
		})
		return
	}

	baseURL := constant.ChannelBaseURLs[channel.Type]
	if channel.GetBaseURL() != "" {
		baseURL = channel.GetBaseURL()
	}

	key := strings.Split(channel.Key, "\n")[0]
	version, err := ollama.FetchOllamaVersion(baseURL, key)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": fmt.Sprintf("获取Ollama版本失败: %s", err.Error()),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"version": version,
		},
	})
}
