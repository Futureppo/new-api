package tavily

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func badResponse(message string) *types.NewAPIError {
	return types.NewErrorWithStatusCode(errors.New(message), types.ErrorCodeBadResponseBody, http.StatusBadGateway, types.ErrOptionWithSkipRetry())
}

func (*Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (any, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, badResponse("empty Tavily response")
	}
	if resp.StatusCode != http.StatusOK {
		apiErr := service.RelayErrorHandler(c.Request.Context(), resp, false)
		service.ResetStatusCode(apiErr, c.GetString("status_code_mapping"))
		return nil, apiErr
	}
	defer service.CloseResponseBodyGracefully(resp)
	body, err := io.ReadAll(resp.Body)
	var result struct {
		Usage struct {
			Credits *int `json:"credits"`
		} `json:"usage"`
	}
	if err != nil || common.Unmarshal(body, &result) != nil || result.Usage.Credits == nil || *result.Usage.Credits < 0 {
		return nil, badResponse("missing or invalid Tavily usage.credits")
	}
	root := gjson.ParseBytes(body)
	if !root.Get("results").IsArray() {
		return nil, badResponse("missing Tavily results")
	}
	info.TavilyCredits = *result.Usage.Credits
	info.PriceData.Quota, err = service.TavilyQuota(info.PriceData, info.TavilyCredits)
	if err != nil {
		return nil, badResponse(err.Error())
	}
	info.SetFirstResponseTime()
	switch req := info.Request.(type) {
	case *dto.TavilyRequest:
		if string((*req)["include_usage"]) != "true" {
			body, err = sjson.DeleteBytes(body, "usage")
			if err != nil {
				return nil, badResponse("invalid Tavily usage")
			}
		}
		c.Data(http.StatusOK, gin.MIMEJSON, body)
	case *dto.GeneralOpenAIRequest:
		text := renderResults(constant.EndpointType(info.UpstreamModelName), root)
		writeChat(c, info, text, req.StreamOptions.GetIncludeUsage())
	default:
		return nil, badResponse("invalid Tavily request")
	}
	return &dto.Usage{UsageSource: "tavily"}, nil
}

func renderResults(op constant.EndpointType, root gjson.Result) string {
	var out strings.Builder
	index := 0
	root.Get("results").ForEach(func(_, item gjson.Result) bool {
		index++
		if index > 1 {
			out.WriteString("\n\n")
		}
		if op == constant.EndpointTypeTavilyMap {
			fmt.Fprintf(&out, "%d. <%s>", index, item.String())
			return true
		}
		title, url := item.Get("title").String(), item.Get("url").String()
		if title == "" {
			title = url
		}
		content := item.Get("raw_content").String()
		if op == constant.EndpointTypeTavilySearch {
			content = item.Get("content").String()
		}
		fmt.Fprintf(&out, "%d. [%s](%s)\n\n%s", index, title, url, content)
		return true
	})
	root.Get("failed_results").ForEach(func(_, item gjson.Result) bool {
		fmt.Fprintf(&out, "\n\n- %s — %s", item.Get("url").String(), item.Get("error").String())
		return true
	})
	if out.Len() == 0 {
		return "No results."
	}
	return strings.TrimSpace(out.String())
}

func writeChat(c *gin.Context, info *relaycommon.RelayInfo, content string, includeUsage bool) {
	id, created, model := helper.GetResponseID(c), time.Now().Unix(), info.GetDisplayModelName()
	usage := gin.H{"credits": info.TavilyCredits, "prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0}
	if !info.IsStream {
		c.JSON(http.StatusOK, gin.H{
			"id": id, "created": created, "model": model, "object": "chat.completion", "usage": usage,
			"choices": []gin.H{{"index": 0, "message": gin.H{"role": "assistant", "content": content}, "finish_reason": "stop"}},
		})
		return
	}
	// Upstream has completed and is billable even if the downstream disconnects.
	helper.SetEventStreamHeaders(c)
	if helper.ObjectData(c, helper.GenerateStartEmptyResponse(id, created, model, nil)) != nil {
		return
	}
	for len(content) > 0 {
		n := min(2048, len(content))
		for n < len(content) && !utf8.RuneStart(content[n]) {
			n--
		}
		chunk := helper.GenerateStartEmptyResponse(id, created, model, nil)
		chunk.Choices[0].Delta.Role = ""
		chunk.Choices[0].Delta.Content = common.GetPointer(content[:n])
		if helper.ObjectData(c, chunk) != nil {
			return
		}
		content = content[n:]
	}
	if helper.ObjectData(c, helper.GenerateStopResponse(id, created, model, "stop")) != nil {
		return
	}
	if includeUsage {
		_ = helper.ObjectData(c, gin.H{"id": id, "created": created, "model": model, "object": "chat.completion.chunk", "choices": []any{}, "usage": usage})
	}
	helper.Done(c)
}
