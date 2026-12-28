package tavily

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestTavilyEstimateCredits(t *testing.T) {
	for _, tc := range []struct {
		op   constant.EndpointType
		body string
		want int
	}{
		{constant.EndpointTypeTavilySearch, `{"query":"x","search_depth":"ultra-fast"}`, 1},
		{constant.EndpointTypeTavilySearch, `{"query":"x","auto_parameters":true}`, 2},
		{constant.EndpointTypeTavilySearch, `{"query":"x","auto_parameters":true,"search_depth":"basic"}`, 1},
		{constant.EndpointTypeTavilyExtract, `{"urls":"a"}`, 1},
		{constant.EndpointTypeTavilyExtract, `{"urls":["a","b","c","d","e","f"],"extract_depth":"advanced"}`, 4},
		{constant.EndpointTypeTavilyMap, `{"url":"a","instructions":"x","limit":11}`, 4},
		{constant.EndpointTypeTavilyCrawl, `{"url":"a"}`, 15},
		{constant.EndpointTypeTavilyCrawl, `{"url":"a","instructions":"x","limit":11,"extract_depth":"advanced"}`, 10},
	} {
		t.Run(string(tc.op), func(t *testing.T) {
			got, err := estimate(tc.op, []byte(tc.body))
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestTavilyValidateAndSanitize(t *testing.T) {
	for _, input := range []string{`{"url":"x","limit":-1}`, `{"stream":true,"url":"x"}`, `{}`, `null`} {
		_, _, err := Prepare(constant.EndpointTypeTavilyMap, []byte(input))
		require.Error(t, err)
	}
	body, _, err := Prepare(constant.EndpointTypeTavilyMap, []byte(`{"url":"x","api_key":"secret","model":"internal","group":"private","stream_options":{},"include_usage":false,"future":false,"limit":0}`))
	require.NoError(t, err)
	require.JSONEq(t, `{"url":"x","include_usage":true,"future":false,"limit":0}`, string(body))
	_, _, err = Prepare(constant.EndpointTypeTavilyExtract, []byte(`{"urls":[]}`))
	require.Error(t, err)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "tavily-search"}}
	_, err = (&Adaptor{}).ConvertOpenAIRequest(nil, info, &dto.GeneralOpenAIRequest{Messages: []dto.Message{{Role: "system", Content: "hidden"}}})
	require.Error(t, err)
}

func TestTavilyResultFormats(t *testing.T) {
	response := gjson.Parse(`{"results":[{"url":"https://a","raw_content":"正文"},{"url":"https://b","raw_content":"article"}],"failed_results":[{"url":"https://c","error":"timeout"}]}`)
	text := renderResults(constant.EndpointTypeTavilyExtract, response)
	for _, s := range []string{"正文", "article", "https://a", "https://b", "https://c", "timeout"} {
		require.Contains(t, text, s)
	}
	require.Equal(t, "1. <https://a>\n\n2. <https://b>", renderResults(constant.EndpointTypeTavilyMap, gjson.Parse(`{"results":["https://a","https://b"]}`)))
	require.NotEmpty(t, strings.TrimSpace(renderResults(constant.EndpointTypeTavilySearch, gjson.Parse(`{"results":[]}`))))
}
