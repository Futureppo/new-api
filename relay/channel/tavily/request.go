package tavily

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

var ModelList = []string{
	string(constant.EndpointTypeTavilySearch), string(constant.EndpointTypeTavilyExtract),
	string(constant.EndpointTypeTavilyMap), string(constant.EndpointTypeTavilyCrawl),
}

func (a *Adaptor) ConvertOpenAIRequest(_ *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) (any, error) {
	if len(request.Tools) > 0 || len(request.Functions) > 0 || (request.N != nil && *request.N != 1) {
		return nil, errors.New("Tavily expects a single text query without tools")
	}
	var content string
	for i := len(request.Messages) - 1; i >= 0; i-- {
		if request.Messages[i].Role == "user" {
			content = strings.TrimSpace(request.Messages[i].StringContent())
			break
		}
	}
	if content == "" {
		return nil, errors.New("Tavily requires text in the last user message")
	}
	fields := dto.TavilyRequest{}
	if len(request.Tavily) > 0 {
		if common.Unmarshal(request.Tavily, &fields) != nil || fields == nil {
			return nil, errors.New("tavily must be an object")
		}
	}
	key, value := "url", any(content)
	switch constant.EndpointType(info.UpstreamModelName) {
	case constant.EndpointTypeTavilySearch:
		key = "query"
	case constant.EndpointTypeTavilyExtract:
		var urls []string
		for _, line := range strings.Split(content, "\n") {
			if url := strings.TrimSpace(line); url != "" {
				urls = append(urls, url)
			}
		}
		key, value = "urls", urls
	case constant.EndpointTypeTavilyMap, constant.EndpointTypeTavilyCrawl:
		if len(strings.Fields(content)) != 1 {
			return nil, errors.New("Tavily Map and Crawl require one URL")
		}
	default:
		return nil, fmt.Errorf("unsupported Tavily model %q", info.UpstreamModelName)
	}
	raw, err := common.Marshal(value)
	fields[key] = raw
	return fields, err
}

// Prepare runs after parameter overrides on every attempt, including channel tests.
func Prepare(endpoint constant.EndpointType, body []byte) ([]byte, int, error) {
	var fields dto.TavilyRequest
	if common.Unmarshal(body, &fields) != nil || fields == nil {
		return nil, 0, errors.New("expected a Tavily JSON object")
	}
	for _, key := range []string{"api_key", "model", "group", "provider", "stream_options", "messages", "tavily", "session_id", "trace"} {
		delete(fields, key)
	}
	if stream := fields["stream"]; len(stream) != 0 && string(stream) != "false" {
		return nil, 0, errors.New("use Chat Completions for Tavily streaming")
	}
	delete(fields, "stream")
	fields["include_usage"] = []byte("true")
	body, err := common.Marshal(fields)
	if err != nil {
		return nil, 0, err
	}
	credits, err := estimate(endpoint, body)
	return body, credits, err
}

func estimate(endpoint constant.EndpointType, body []byte) (int, error) {
	var input struct {
		Query          string          `json:"query"`
		URL            string          `json:"url"`
		URLs           json.RawMessage `json:"urls"`
		Limit          *int            `json:"limit"`
		Instructions   string          `json:"instructions"`
		SearchDepth    string          `json:"search_depth"`
		ExtractDepth   string          `json:"extract_depth"`
		AutoParameters bool            `json:"auto_parameters"`
	}
	if err := common.Unmarshal(body, &input); err != nil {
		return 0, err
	}
	extraction := 1
	if input.ExtractDepth == "advanced" {
		extraction = 2
	}
	switch endpoint {
	case constant.EndpointTypeTavilySearch:
		if strings.TrimSpace(input.Query) == "" {
			return 0, errors.New("query is required")
		}
		if input.SearchDepth == "advanced" || (input.AutoParameters && input.SearchDepth == "") {
			return 2, nil
		}
		return 1, nil
	case constant.EndpointTypeTavilyExtract:
		var urls []string
		if common.GetJsonType(input.URLs) == "string" {
			var url string
			if err := common.Unmarshal(input.URLs, &url); err != nil {
				return 0, err
			}
			urls = []string{url}
		} else if err := common.Unmarshal(input.URLs, &urls); err != nil {
			return 0, errors.New("urls must be a URL or array of URLs")
		}
		if len(urls) < 1 || len(urls) > 20 {
			return 0, errors.New("expected 1 to 20 URLs")
		}
		for _, url := range urls {
			if strings.TrimSpace(url) == "" {
				return 0, errors.New("empty extraction URL")
			}
		}
		return (len(urls) + 4) / 5 * extraction, nil
	case constant.EndpointTypeTavilyMap, constant.EndpointTypeTavilyCrawl:
		if strings.TrimSpace(input.URL) == "" {
			return 0, errors.New("url is required")
		}
		limit := 50
		if input.Limit != nil {
			limit = *input.Limit
		}
		if limit < 0 {
			return 0, errors.New("limit must not be negative")
		}
		// Keep an explicit zero on the wire. Reserve at least one batch.
		limit = max(limit, 1)
		credits := (limit-1)/10 + 1
		if strings.TrimSpace(input.Instructions) != "" {
			credits *= 2
		}
		if endpoint == constant.EndpointTypeTavilyCrawl {
			credits += ((limit-1)/5 + 1) * extraction
		}
		return credits, nil
	default:
		return 0, errors.New("unsupported Tavily model")
	}
}
