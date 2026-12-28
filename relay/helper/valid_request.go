package helper

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/pkg/vertexmodel"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/types"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
)

func GetAndValidateRequest(c *gin.Context, format types.RelayFormat) (request dto.Request, err error) {
	relayMode := relayconstant.Path2RelayMode(c.Request.URL.Path)
	if common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeVertexAi && vertexmodel.NativeAction(c.Request.URL.Path) != "" {
		return dto.ParseVertexRequest(c)
	}

	switch format {
	case types.RelayFormatOpenAIDecisions, types.RelayFormatGeminiDecisions:
		var r dto.Request = &dto.OpenAIDecisionsRequest{}
		if format == types.RelayFormatGeminiDecisions || common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeGemini {
			r = &dto.GeminiDecisionsRequest{}
		} else if common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeOpenRouter {
			r = &dto.OpenRouterDecisionsRequest{}
		} else if constant.SupportsNamedDecisions(common.GetContextKeyInt(c, constant.ContextKeyChannelType)) {
			r = &dto.TypeSafeRequest{}
		}
		err = common.UnmarshalBodyReusable(c, r)
		if err != nil && !common.IsRequestBodyTooLargeError(err) {
			err = types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		request = r
	case types.RelayFormatTavily:
		r := &dto.TavilyRequest{}
		err = common.UnmarshalBodyReusable(c, r)
		request = r
	case types.RelayFormatTypeSafe:
		r := &dto.TypeSafeRequest{}
		err = common.UnmarshalBodyReusable(c, r)
		if err != nil && !common.IsRequestBodyTooLargeError(err) {
			err = types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		request = r
	case types.RelayFormatMistralNative, types.RelayFormatMistralRealtime:
		request, err = dto.ParseMistralNativeRequest(c)
		if err != nil && !common.IsRequestBodyTooLargeError(err) {
			err = types.NewOpenAIError(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
	case types.RelayFormatOpenAI:
		request, err = GetAndValidateTextRequest(c, relayMode)
	case types.RelayFormatGemini:
		if strings.Contains(c.Request.URL.Path, ":embedContent") {
			request, err = GetAndValidateGeminiEmbeddingRequest(c)
		} else if strings.Contains(c.Request.URL.Path, ":batchEmbedContents") {
			request, err = GetAndValidateGeminiBatchEmbeddingRequest(c)
		} else {
			request, err = GetAndValidateGeminiRequest(c)
		}
	case types.RelayFormatClaude:
		request, err = GetAndValidateClaudeRequest(c)
	case types.RelayFormatOpenAIResponses:
		request, err = GetAndValidateResponsesRequest(c)
	case types.RelayFormatOpenAIResponsesCompaction:
		request, err = GetAndValidateResponsesCompactionRequest(c)

	case types.RelayFormatOpenAIImage:
		request, err = GetAndValidOpenAIImageRequest(c, relayMode)
	case types.RelayFormatEmbedding:
		request, err = GetAndValidateEmbeddingRequest(c, relayMode)
	case types.RelayFormatRerank:
		request, err = GetAndValidateRerankRequest(c)
	case types.RelayFormatOpenAIAudio:
		request, err = GetAndValidAudioRequest(c, relayMode)
	case types.RelayFormatOpenAIRealtime:
		request = &dto.BaseRequest{}
	case types.RelayFormatOpenAILocalSearch:
		request, err = GetAndValidateOpenAILocalSearchRequest(c)
	default:
		return nil, fmt.Errorf("unsupported relay format: %s", format)
	}
	return request, err
}

func GetAndValidateOpenAILocalSearchRequest(c *gin.Context) (*dto.OpenAILocalSearchRequest, error) {
	request := &dto.OpenAILocalSearchRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if strings.TrimSpace(request.Prompt) == "" {
		return nil, errors.New("prompt is required")
	}
	return request, nil
}

func GetAndValidAudioRequest(c *gin.Context, relayMode int) (*dto.AudioRequest, error) {
	audioRequest := &dto.AudioRequest{}
	err := unmarshalOpenAIMediaRequest(c, audioRequest)
	if err != nil {
		return nil, err
	}
	if common.GetContextKeyInt(c, constant.ContextKeyChannelType) != constant.ChannelTypeOpenRouter && len(audioRequest.InputTurns) > 0 {
		return nil, errors.New("multi-speaker input requires an OpenRouter channel")
	}
	if common.GetContextKeyInt(c, constant.ContextKeyChannelType) != constant.ChannelTypeOpenAI && audioRequest.Voice.ID != "" {
		return nil, errors.New("custom voice objects are only supported by the official OpenAI channel")
	}
	switch relayMode {
	case relayconstant.RelayModeAudioSpeech:
		if audioRequest.Model == "" {
			return nil, errors.New("model is required")
		}
	default:
		if audioRequest.Model == "" {
			return nil, errors.New("model is required")
		}
		if audioRequest.ResponseFormat == "" {
			audioRequest.ResponseFormat = "json"
		}
	}
	return audioRequest, nil
}

func GetAndValidateRerankRequest(c *gin.Context) (*dto.RerankRequest, error) {
	var rerankRequest *dto.RerankRequest
	err := common.UnmarshalBodyReusable(c, &rerankRequest)
	if err != nil {
		logger.LogError(c, fmt.Sprintf("getAndValidateTextRequest failed: %s", err.Error()))
		return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}

	if len(rerankRequest.QueryObject) > 0 {
		channelType := common.GetContextKeyInt(c, constant.ContextKeyChannelType)
		if channelType != constant.ChannelTypeQianwenAI && channelType != constant.ChannelTypeJina {
			return nil, types.NewError(fmt.Errorf("query objects require a multimodal rerank model"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
		}
	}
	if rerankRequest.Query == "" && len(rerankRequest.QueryObject) == 0 {
		return nil, types.NewError(fmt.Errorf("query is empty"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}
	if len(rerankRequest.Documents) == 0 {
		return nil, types.NewError(fmt.Errorf("documents is empty"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}
	return rerankRequest, nil
}

func GetAndValidateEmbeddingRequest(c *gin.Context, relayMode int) (*dto.EmbeddingRequest, error) {
	var embeddingRequest *dto.EmbeddingRequest
	err := common.UnmarshalBodyReusable(c, &embeddingRequest)
	if err != nil {
		logger.LogError(c, fmt.Sprintf("getAndValidateTextRequest failed: %s", err.Error()))
		return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}

	if embeddingRequest.Input == nil {
		return nil, fmt.Errorf("input is empty")
	}
	if relayMode == relayconstant.RelayModeModerations && embeddingRequest.Model == "" {
		embeddingRequest.Model = "omni-moderation-latest"
	}
	if relayMode == relayconstant.RelayModeEmbeddings && embeddingRequest.Model == "" {
		embeddingRequest.Model = c.Param("model")
	}
	return embeddingRequest, nil
}

func GetAndValidateResponsesRequest(c *gin.Context) (*dto.OpenAIResponsesRequest, error) {
	request := &dto.OpenAIResponsesRequest{}
	err := common.UnmarshalBodyReusable(c, request)
	if err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	channelType := common.GetContextKeyInt(c, constant.ContextKeyChannelType)
	if channelType == constant.ChannelTypeOpenAI && request.Background != nil && *request.Background {
		return nil, ValidateResponsesBackground(request.Background)
	}
	if request.Input == nil && channelType != constant.ChannelTypeOpenAI && !(channelType == constant.ChannelTypeDeepSeek &&
		len(request.Instructions) > 0 && string(request.Instructions) != "null") {
		return nil, errors.New("input is required")
	}
	return request, nil
}

func ValidateResponsesBackground(background *bool) *types.NewAPIError {
	if background != nil && *background {
		return types.NewErrorWithStatusCode(errors.New("background=true is not supported: response retrieval and deferred settlement are unavailable"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	return nil
}

func GetAndValidateResponsesCompactionRequest(c *gin.Context) (*dto.OpenAIResponsesCompactionRequest, error) {
	request := &dto.OpenAIResponsesCompactionRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	return request, nil
}

func GetAndValidOpenAIImageRequest(c *gin.Context, relayMode int) (*dto.ImageRequest, error) {
	imageRequest := &dto.ImageRequest{}
	if common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeQianwenAI {
		if err := unmarshalOpenAIMediaRequest(c, imageRequest); err != nil {
			return nil, err
		}
		if imageRequest.Model == "" {
			return nil, errors.New("model is required")
		}
		return imageRequest, nil
	}
	if common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeOpenAI || common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeOpenRouter || common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeVertexAi {
		if err := unmarshalOpenAIMediaRequest(c, imageRequest); err != nil {
			return nil, err
		}
		if imageRequest.Model == "" {
			return nil, errors.New("model is required")
		}
		return imageRequest, nil
	}

	switch relayMode {
	case relayconstant.RelayModeImagesEdits:
		if strings.Contains(c.Request.Header.Get("Content-Type"), "multipart/form-data") {
			_, err := c.MultipartForm()
			if err != nil {
				return nil, fmt.Errorf("failed to parse image edit form request: %w", err)
			}
			formData := c.Request.PostForm
			imageRequest.Prompt = formData.Get("prompt")
			imageRequest.Model = formData.Get("model")
			imageRequest.N = common.GetPointer(uint(common.String2Int(formData.Get("n"))))
			imageRequest.Quality = formData.Get("quality")
			imageRequest.Size = formData.Get("size")
			if imageValue := formData.Get("image"); imageValue != "" {
				imageRequest.Image, _ = common.Marshal(imageValue)
			}

			if imageRequest.Model == "gpt-image-1" {
				if imageRequest.Quality == "" {
					imageRequest.Quality = "standard"
				}
			}
			if imageRequest.N == nil || *imageRequest.N == 0 {
				imageRequest.N = common.GetPointer(uint(1))
			}

			hasWatermark := formData.Has("watermark")
			if hasWatermark {
				watermark := formData.Get("watermark") == "true"
				imageRequest.Watermark = &watermark
			}
			break
		}
		fallthrough
	default:
		err := common.UnmarshalBodyReusable(c, imageRequest)
		if err != nil {
			return nil, err
		}

		if imageRequest.Model == "" {
			//imageRequest.Model = "dall-e-3"
			return nil, errors.New("model is required")
		}

		if strings.Contains(imageRequest.Size, "×") {
			return nil, errors.New("size an unexpected error occurred in the parameter, please use 'x' instead of the multiplication sign '×'")
		}

		// Not "256x256", "512x512", or "1024x1024"
		if imageRequest.Model == "dall-e-2" || imageRequest.Model == "dall-e" {
			if imageRequest.Size != "" && imageRequest.Size != "256x256" && imageRequest.Size != "512x512" && imageRequest.Size != "1024x1024" {
				return nil, errors.New("size must be one of 256x256, 512x512, or 1024x1024 for dall-e-2 or dall-e")
			}
			if imageRequest.Size == "" {
				imageRequest.Size = "1024x1024"
			}
		} else if imageRequest.Model == "dall-e-3" {
			if imageRequest.Size != "" && imageRequest.Size != "1024x1024" && imageRequest.Size != "1024x1792" && imageRequest.Size != "1792x1024" {
				return nil, errors.New("size must be one of 1024x1024, 1024x1792 or 1792x1024 for dall-e-3")
			}
			if imageRequest.Quality == "" {
				imageRequest.Quality = "standard"
			}
			if imageRequest.Size == "" {
				imageRequest.Size = "1024x1024"
			}
		} else if imageRequest.Model == "gpt-image-1" {
			if imageRequest.Quality == "" {
				imageRequest.Quality = "auto"
			}
		}

		//if imageRequest.Prompt == "" {
		//	return nil, errors.New("prompt is required")
		//}

		if imageRequest.N == nil || *imageRequest.N == 0 {
			imageRequest.N = common.GetPointer(uint(1))
		}
	}

	return imageRequest, nil
}

// Multipart values are strings on the wire. Parse the scalar fields needed for
// relay dispatch without changing the original form forwarded to the provider.
func unmarshalOpenAIMediaRequest(c *gin.Context, request any) error {
	if !strings.Contains(c.GetHeader("Content-Type"), "multipart/form-data") {
		return common.UnmarshalBodyReusable(c, request)
	}
	form, err := common.ParseMultipartFormReusable(c)
	if err != nil {
		return err
	}
	defer form.RemoveAll()
	fields := make(map[string]any)
	for key, values := range form.Value {
		if common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeOpenRouter {
			normalized := strings.TrimSuffix(key, "[]")
			if normalized == "timestamp_granularities" || normalized == "keyterms" {
				if len(values) == 1 && strings.HasPrefix(strings.TrimSpace(values[0]), "[") {
					var parsed []string
					if err := common.UnmarshalJsonStr(values[0], &parsed); err != nil {
						return fmt.Errorf("%s must be an array of strings", key)
					}
					fields[normalized] = parsed
				} else {
					fields[normalized] = values
				}
				continue
			}
			if len(values) == 1 {
				value := values[0]
				switch normalized {
				case "diarize":
					parsed, err := strconv.ParseBool(value)
					if err != nil {
						return fmt.Errorf("%s must be a boolean", key)
					}
					fields[normalized] = parsed
					continue
				case "temperature":
					parsed, err := strconv.ParseFloat(value, 64)
					if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
						return fmt.Errorf("%s must be a number", key)
					}
					fields[normalized] = parsed
					continue
				case "seed":
					parsed, err := strconv.ParseInt(value, 10, 64)
					if err != nil {
						return fmt.Errorf("seed must be an integer")
					}
					fields[normalized] = parsed
					continue
				case "provider", "trace", "input_references", "input_audio":
					var parsed any
					if err := common.UnmarshalJsonStr(value, &parsed); err != nil {
						return fmt.Errorf("%s must be valid JSON", key)
					}
					fields[normalized] = parsed
					continue
				}
			}
		}
		if len(values) != 1 {
			fields[key] = values
			continue
		}
		value := values[0]
		switch key {
		case "extra_fields":
			if common.GetContextKeyInt(c, constant.ContextKeyChannelType) == constant.ChannelTypeVertexAi {
				var extra any
				if err := common.UnmarshalJsonStr(value, &extra); err != nil {
					return err
				}
				fields[key] = extra
			} else {
				fields[key] = value
			}
		case "stream", "watermark", "prompt_extend", "enable_thinking":
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("%s must be a boolean", key)
			}
			fields[key] = parsed
		case "seed":
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return fmt.Errorf("seed must be an integer")
			}
			fields[key] = parsed
		case "n", "partial_images", "output_compression":
			parsed, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return fmt.Errorf("%s must be a non-negative integer", key)
			}
			fields[key] = parsed
		case "speed", "temperature":
			parsed, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return fmt.Errorf("%s must be a number", key)
			}
			fields[key] = parsed
		default:
			fields[key] = value
		}
	}
	body, err := common.Marshal(fields)
	if err != nil {
		return err
	}
	return common.Unmarshal(body, request)
}

func GetAndValidateClaudeRequest(c *gin.Context) (textRequest *dto.ClaudeRequest, err error) {
	textRequest = &dto.ClaudeRequest{}
	err = common.UnmarshalBodyReusable(c, textRequest)
	if err != nil {
		return nil, err
	}
	if textRequest.Messages == nil || len(textRequest.Messages) == 0 {
		return nil, errors.New("field messages is required")
	}
	if textRequest.Model == "" {
		return nil, errors.New("field model is required")
	}

	//if textRequest.Stream {
	//	relayInfo.IsStream = true
	//}

	return textRequest, nil
}

func GetAndValidateTextRequest(c *gin.Context, relayMode int) (*dto.GeneralOpenAIRequest, error) {
	textRequest := &dto.GeneralOpenAIRequest{}
	err := common.UnmarshalBodyReusable(c, textRequest)
	if err != nil {
		return nil, err
	}
	if textRequest.LogProbs != nil {
		if relayMode == relayconstant.RelayModeCompletions {
			if textRequest.LogProbs.Int == nil {
				return nil, errors.New("logprobs must be an integer for completions")
			}
		} else if textRequest.LogProbs.Bool == nil {
			return nil, errors.New("logprobs must be a boolean for chat completions")
		}
	}

	if relayMode == relayconstant.RelayModeModerations && textRequest.Model == "" {
		textRequest.Model = "text-moderation-latest"
	}
	if relayMode == relayconstant.RelayModeEmbeddings && textRequest.Model == "" {
		textRequest.Model = c.Param("model")
	}

	if lo.FromPtrOr(textRequest.MaxTokens, uint(0)) > math.MaxInt32/2 {
		return nil, errors.New("max_tokens is invalid")
	}
	if textRequest.Model == "" {
		return nil, errors.New("model is required")
	}
	if textRequest.WebSearchOptions != nil {
		if textRequest.WebSearchOptions.SearchContextSize != "" {
			validSizes := map[string]bool{
				"high":   true,
				"medium": true,
				"low":    true,
			}
			if !validSizes[textRequest.WebSearchOptions.SearchContextSize] {
				return nil, errors.New("invalid search_context_size, must be one of: high, medium, low")
			}
		} else {
			textRequest.WebSearchOptions.SearchContextSize = "medium"
		}
	}
	switch relayMode {
	case relayconstant.RelayModeCompletions:
		if textRequest.Prompt == "" {
			return nil, errors.New("field prompt is required")
		}
	case relayconstant.RelayModeChatCompletions:
		// For FIM (Fill-in-the-middle) requests with prefix/suffix, messages is optional
		// It will be filled by provider-specific adaptors if needed (e.g., SiliconFlow)。Or it is allowed by model vendor(s) (e.g., DeepSeek)
		if len(textRequest.Messages) == 0 && textRequest.Prefix == nil && textRequest.Suffix == nil {
			return nil, errors.New("field messages is required")
		}
	case relayconstant.RelayModeEmbeddings:
	case relayconstant.RelayModeModerations:
		if textRequest.Input == nil || textRequest.Input == "" {
			return nil, errors.New("field input is required")
		}
	case relayconstant.RelayModeEdits:
		if textRequest.Instruction == "" {
			return nil, errors.New("field instruction is required")
		}
	}
	return textRequest, nil
}

func GetAndValidateGeminiRequest(c *gin.Context) (*dto.GeminiChatRequest, error) {
	request := &dto.GeminiChatRequest{}
	err := common.UnmarshalBodyReusable(c, request)
	if err != nil {
		return nil, err
	}
	if len(request.Contents) == 0 && len(request.Requests) == 0 {
		return nil, errors.New("contents is required")
	}

	//if c.Query("alt") == "sse" {
	//	relayInfo.IsStream = true
	//}

	return request, nil
}

func GetAndValidateGeminiEmbeddingRequest(c *gin.Context) (*dto.GeminiEmbeddingRequest, error) {
	request := &dto.GeminiEmbeddingRequest{}
	err := common.UnmarshalBodyReusable(c, request)
	if err != nil {
		return nil, err
	}
	return request, nil
}

func GetAndValidateGeminiBatchEmbeddingRequest(c *gin.Context) (*dto.GeminiBatchEmbeddingRequest, error) {
	request := &dto.GeminiBatchEmbeddingRequest{}
	err := common.UnmarshalBodyReusable(c, request)
	if err != nil {
		return nil, err
	}
	return request, nil
}
