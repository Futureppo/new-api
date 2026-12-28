package tavily

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/gin-gonic/gin"
)

type Adaptor struct{}

func (*Adaptor) Init(info *relaycommon.RelayInfo) { info.DisablePing = true }
func (*Adaptor) GetChannelName() string           { return "Tavily" }
func (*Adaptor) GetModelList() []string           { return ModelList }

func (*Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if info.ChannelType != constant.ChannelTypeTavily || !constant.IsTavilyEndpoint(constant.EndpointType(info.UpstreamModelName)) {
		return "", errUnsupported
	}
	path := "/" + strings.TrimPrefix(info.UpstreamModelName, "tavily-")
	switch info.RelayMode {
	case relayconstant.RelayModeTavily:
		if constant.TavilyEndpointForPath(strings.SplitN(info.RequestURLPath, "?", 2)[0]) != constant.EndpointType(info.UpstreamModelName) {
			return "", errors.New("Tavily model does not match the requested endpoint")
		}
	case relayconstant.RelayModeChatCompletions:
	default:
		return "", errUnsupported
	}
	base := strings.TrimRight(strings.TrimSpace(info.ChannelBaseUrl), "/")
	if base == "" {
		base = constant.ChannelBaseURLs[constant.ChannelTypeTavily]
	}
	return strings.TrimSuffix(base, "/v1") + path, nil
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, h *http.Header, info *relaycommon.RelayInfo) error {
	channel.SetupApiRequestHeader(info, c, h)
	return a.FinalizeRequestHeader(c, h, info)
}

func (*Adaptor) FinalizeRequestHeader(_ *gin.Context, h *http.Header, info *relaycommon.RelayInfo) error {
	key := strings.TrimSpace(info.ApiKey)
	if key == "" || strings.ContainsAny(key, "\r\n") {
		return errors.New("invalid Tavily channel key")
	}
	h.Del("X-Api-Key")
	h.Set("Authorization", "Bearer "+key)
	h.Set("Accept", gin.MIMEJSON)
	h.Set("Content-Type", gin.MIMEJSON)
	return nil
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) (any, error) {
	return channel.DoApiRequest(a, c, info, body)
}

var errUnsupported = errors.New("Tavily supports Search, Extract, Map, Crawl and Chat Completions")

func (*Adaptor) ConvertClaudeRequest(*gin.Context, *relaycommon.RelayInfo, *dto.ClaudeRequest) (any, error) {
	return nil, errUnsupported
}
func (*Adaptor) ConvertGeminiRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeminiChatRequest) (any, error) {
	return nil, errUnsupported
}
func (*Adaptor) ConvertRerankRequest(*gin.Context, int, dto.RerankRequest) (any, error) {
	return nil, errUnsupported
}
func (*Adaptor) ConvertEmbeddingRequest(*gin.Context, *relaycommon.RelayInfo, dto.EmbeddingRequest) (any, error) {
	return nil, errUnsupported
}
func (*Adaptor) ConvertAudioRequest(*gin.Context, *relaycommon.RelayInfo, dto.AudioRequest) (io.Reader, error) {
	return nil, errUnsupported
}
func (*Adaptor) ConvertImageRequest(*gin.Context, *relaycommon.RelayInfo, dto.ImageRequest) (any, error) {
	return nil, errUnsupported
}
func (*Adaptor) ConvertOpenAIResponsesRequest(*gin.Context, *relaycommon.RelayInfo, dto.OpenAIResponsesRequest) (any, error) {
	return nil, errUnsupported
}

var _ channel.Adaptor = (*Adaptor)(nil)
