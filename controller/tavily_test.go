package controller

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel/tavily"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"gorm.io/gorm"
)

func setupTavilyGateway(t *testing.T, base, key string) (*gorm.DB, *gin.Engine, *model.Channel) {
	t.Helper()
	db, engine, ch := setupTypeSafeGateway(t, base, key)
	ch.Type, ch.Models = constant.ChannelTypeTavily, strings.Join(tavily.ModelList, ",")
	require.NoError(t, ch.Save())
	require.NoError(t, ch.UpdateAbilities(db))
	engine.POST("/v1/search", RelaySearch)
	for _, path := range []string{"/v1/map", "/v1/crawl", "/v1/extract"} {
		engine.POST(path, func(c *gin.Context) { Relay(c, types.RelayFormatTavily) })
	}
	return db, engine, ch
}

func TestTavilyGateway(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		fields := gjson.ParseBytes(body)
		require.Equal(t, "Bearer upstream", r.Header.Get("Authorization"))
		require.Equal(t, "application/json", r.Header.Get("Accept"))
		for _, key := range []string{"api_key", "model", "group", "provider", "messages", "stream", "stream_options"} {
			require.False(t, fields.Get(key).Exists(), key)
		}
		require.True(t, fields.Get("include_usage").Bool())
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/search":
			require.Equal(t, "新闻", fields.Get("query").String())
			require.Equal(t, "0", fields.Get("max_results").Raw)
			require.Equal(t, "false", fields.Get("include_answer").Raw)
			require.Equal(t, "advanced", fields.Get("search_depth").String())
			_, _ = io.WriteString(w, `{"results":[{"title":"标题","url":"https://a","content":"摘要"}],"request_id":"rid","usage":{"credits":2}}`)
		case "/extract":
			require.Len(t, fields.Get("urls").Array(), 2)
			_, _ = io.WriteString(w, `{"results":[{"url":"https://a","raw_content":"正文"}],"failed_results":[{"url":"https://b","error":"timeout"}],"usage":{"credits":0}}`)
		case "/map":
			require.Equal(t, "https://a", fields.Get("url").String())
			_, _ = io.WriteString(w, `{"results":["https://a/1"],"usage":{"credits":1}}`)
		case "/crawl":
			require.Equal(t, "https://a", fields.Get("url").String())
			_, _ = io.WriteString(w, `{"results":[{"url":"https://a","raw_content":"文章"}],"usage":{"credits":3}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	db, engine, ch := setupTavilyGateway(t, server.URL+"/v1/", "upstream")
	ch.ParamOverride = common.GetPointer(`{"include_usage":false,"api_key":"blocked"}`)
	require.NoError(t, ch.Save())
	spent := 0
	for _, tc := range []struct {
		op, native, text, options, want string
		credits                         int
	}{
		{"search", `{"model":"tavily-search","group":"default","api_key":"blocked","provider":"x","query":"新闻","include_answer":false,"max_results":0,"search_depth":"advanced"}`, "新闻", `{"include_answer":false,"max_results":0,"search_depth":"advanced"}`, "1. [标题](https://a)\n\n摘要", 2},
		{"extract", `{"urls":["https://a","https://b"],"include_usage":true}`, "https://a\nhttps://b", "{}", "timeout", 0},
		{"map", `{"url":"https://a","limit":1}`, "https://a", `{"limit":1}`, "https://a/1", 1},
		{"crawl", `{"url":"https://a","limit":10}`, "https://a", `{"limit":10}`, "文章", 3},
	} {
		w := requestTypeSafe(t, engine, "/v1/"+tc.op, tc.native, typeSafeGatewayKey)
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Equal(t, tc.op == "extract", gjson.Get(w.Body.String(), "usage").Exists())
		require.True(t, gjson.Get(w.Body.String(), "results").IsArray())
		spent += tc.credits * 4000
		assertTypeSafeQuota(t, db, spent)
		var expected string
		for _, stream := range []bool{false, true} {
			input := fmt.Sprintf(`{"model":"tavily-%s","messages":[{"role":"user","content":"ignored"},{"role":"user","content":%q}],"stream":%t,"stream_options":{"include_usage":true},"tavily":%s}`, tc.op, tc.text, stream, tc.options)
			w := requestTypeSafe(t, engine, "/v1/chat/completions", input, typeSafeGatewayKey)
			require.Equal(t, 200, w.Code, w.Body.String())
			body := w.Body.String()
			if !stream {
				expected = gjson.Get(body, "choices.0.message.content").String()
				require.Contains(t, expected, tc.want)
				require.EqualValues(t, tc.credits, gjson.Get(body, "usage.credits").Int())
			} else {
				require.Contains(t, body, "[DONE]")
				var joined string
				var usage bool
				for _, line := range strings.Split(body, "\n") {
					event := gjson.Parse(strings.TrimPrefix(line, "data: "))
					joined += event.Get("choices.0.delta.content").String()
					if event.Get("usage.credits").Exists() {
						usage = true
						require.EqualValues(t, tc.credits, event.Get("usage.credits").Int())
					}
				}
				require.True(t, usage)
				require.Equal(t, expected, joined)
			}
			spent += tc.credits * 4000
			assertTypeSafeQuota(t, db, spent)
		}
	}
	require.EqualValues(t, 12, calls.Load())
	var logs []model.Log
	require.NoError(t, db.Where("type = ?", model.LogTypeConsume).Find(&logs).Error)
	require.Len(t, logs, 12)
	for _, log := range logs {
		require.True(t, gjson.Get(log.Other, "tavily_credits").Exists())
		require.EqualValues(t, 0, log.PromptTokens+log.CompletionTokens)
		require.EqualValues(t, log.Quota, gjson.Get(log.Other, "tavily_credits").Int()*4000)
	}
}

func TestTavilyPricingErrorsAndRefund(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		switch gjson.GetBytes(body, "query").String() {
		case "error":
			w.WriteHeader(429)
			_, _ = io.WriteString(w, `{"detail":"busy"}`)
		case "missing":
			_, _ = io.WriteString(w, `{"results":[]}`)
		case "invalid":
			_, _ = io.WriteString(w, `{"usage":{"credits":-1},"results":[]}`)
		default:
			_, _ = io.WriteString(w, `{"usage":{"credits":2},"results":[]}`)
		}
	}))
	defer server.Close()
	db, engine, ch := setupTavilyGateway(t, server.URL, "key")
	oldGroups := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() { _ = ratio_setting.UpdateGroupRatioByJSONString(oldGroups) })
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1.5}`))
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"tavily-search":0.01,"tavily-map":0}`))
	price, ok := ratio_setting.GetModelPrice("tavily-map", false)
	require.True(t, ok)
	require.Zero(t, price)
	for query, code := range map[string]int{"error": 429, "missing": 502, "invalid": 502, "": 400} {
		w := requestTypeSafe(t, engine, "/v1/search", fmt.Sprintf(`{"query":%q}`, query), typeSafeGatewayKey)
		require.Equal(t, code, w.Code, w.Body.String())
		assertTypeSafeQuota(t, db, 0)
	}
	w := requestTypeSafe(t, engine, "/v1/search", `{"query":"ok","include_usage":true}`, typeSafeGatewayKey)
	require.Equal(t, 200, w.Code, w.Body.String())
	assertTypeSafeQuota(t, db, 15000)
	ch.ParamOverride = common.GetPointer(`{"search_depth":"advanced"}`)
	require.NoError(t, ch.Save())
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("quota", 10000).Error)
	w = requestTypeSafe(t, engine, "/v1/search", `{"query":"expensive"}`, typeSafeGatewayKey)
	require.Equal(t, 403, w.Code, w.Body.String())
	require.EqualValues(t, 4, calls.Load())
}

func TestTavilyRetryAndMapping(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") == "Bearer first" {
			require.Equal(t, "advanced", gjson.GetBytes(body, "search_depth").String())
			w.WriteHeader(529)
			_, _ = io.WriteString(w, `{"detail":"busy"}`)
			return
		}
		require.Equal(t, "Bearer second", r.Header.Get("Authorization"))
		require.False(t, gjson.GetBytes(body, "search_depth").Exists())
		_, _ = io.WriteString(w, `{"results":[],"usage":{"credits":1}}`)
	}))
	defer server.Close()
	db, engine, first := setupTavilyGateway(t, server.URL, "first")
	common.RetryTimes = 1
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"alias":0.005}`))
	first.Priority = common.GetPointer(int64(10))
	first.Models = "alias"
	first.ModelMapping = common.GetPointer(`{"alias":"tavily-search"}`)
	first.ParamOverride = common.GetPointer(`{"search_depth":"advanced"}`)
	require.NoError(t, first.Save())
	require.NoError(t, first.UpdateAbilities(db))
	second := &model.Channel{Type: first.Type, Name: "second", BaseURL: &server.URL, Key: "second", Models: "alias", ModelMapping: first.ModelMapping, Group: "default", Status: common.ChannelStatusEnabled, AutoBan: common.GetPointer(0)}
	require.NoError(t, second.Insert())
	w := requestTypeSafe(t, engine, "/v1/search", `{"model":"alias","query":"ok"}`, typeSafeGatewayKey)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.EqualValues(t, 2, calls.Load())
	assertTypeSafeQuota(t, db, 2500)
}

func TestTavilyDiscoveryAndChannelTests(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		require.True(t, gjson.GetBytes(body, "include_usage").Bool())
		require.False(t, gjson.GetBytes(body, "model").Exists())
		if r.URL.Path == "/search" {
			require.EqualValues(t, 1, gjson.GetBytes(body, "max_results").Int())
		}
		_, _ = io.WriteString(w, `{"results":[],"usage":{"credits":1}}`)
	}))
	defer server.Close()
	_, _, ch := setupTavilyGateway(t, server.URL, "key")
	require.Equal(t, 80, ch.Type)
	require.Equal(t, "https://api.tavily.com", constant.ChannelBaseURLs[ch.Type])
	names, err := fetchChannelModelIDsWithKey(ch, server.URL, "key", "")
	require.NoError(t, err)
	require.Equal(t, tavily.ModelList, names)
	require.Equal(t, names, channelId2Models[ch.Type])
	require.Zero(t, calls.Load())
	for _, name := range names {
		for _, endpoint := range []string{"", name, "openai"} {
			res := testChannel(ch, name, endpoint, true)
			require.NoError(t, res.localErr, "%s %s", name, endpoint)
			require.Equal(t, name, res.upstreamModel)
		}
	}
	require.EqualValues(t, 12, calls.Load())
}

func TestTavilyLiveGateway(t *testing.T) {
	if os.Getenv("TAVILY_LIVE_TEST") != "1" {
		t.Skip("set TAVILY_LIVE_TEST=1 and TAVILY_API_KEY to run")
	}
	key := os.Getenv("TAVILY_API_KEY")
	require.NotEmpty(t, key)
	db, engine, _ := setupTavilyGateway(t, "https://api.tavily.com", key)
	w := requestTypeSafe(t, engine, "/v1/search", `{"query":"Tavily","max_results":1,"include_usage":true}`, typeSafeGatewayKey)
	require.Equal(t, 200, w.Code)
	require.EqualValues(t, 1, gjson.Get(w.Body.String(), "usage.credits").Int())
	assertTypeSafeQuota(t, db, 4000)
}

func TestTavilyMarketplaceAndPlayground(t *testing.T) {
	initPlaygroundTestColumns(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		req, _ := io.ReadAll(r.Body)
		require.False(t, gjson.GetBytes(req, "model").Exists())
		require.Equal(t, "/search", r.URL.Path)
		_, _ = io.WriteString(w, `{"results":[{"title":"News","url":"https://a","content":"example"}],"usage":{"credits":1}}`)
	}))
	defer server.Close()
	db, _, ch := setupTavilyGateway(t, server.URL, "upstream")
	require.NoError(t, db.AutoMigrate(&model.Model{}, &model.Vendor{}, &model.Task{}))
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"search-alias":0.008}`))
	ch.Models += ",search-alias"
	ch.ModelMapping = common.GetPointer(`{"search-alias":"tavily-search"}`)
	require.NoError(t, ch.Save())
	require.NoError(t, ch.UpdateAbilities(db))
	model.InvalidatePricingCache()
	t.Cleanup(model.InvalidatePricingCache)
	require.NotEmpty(t, model.GetPricing())
	for _, name := range tavily.ModelList {
		require.Equal(t, []constant.EndpointType{constant.EndpointType(name), constant.EndpointTypeOpenAI}, model.GetModelSupportEndpointTypes(name))
		endpoint := model.GetSupportedEndpointMap()[name]
		require.Equal(t, "POST", endpoint.Method)
		require.Equal(t, "/v1/"+strings.TrimPrefix(name, "tavily-"), endpoint.Path)
	}
	require.Equal(t, model.GetModelSupportEndpointTypes("tavily-search"), model.GetModelSupportEndpointTypes("search-alias"))
	engine := playgroundTestRouter()
	for protocol, body := range map[string]string{"tavily-search": `{"query":"news"}`, "openai": `{"messages":[{"role":"user","content":"news"}]}`} {
		data := `{"model":"search-alias","group":"default","body":` + body + "}"
		w := requestTypeSafe(t, engine, "/pg/protocol/"+protocol, data, "")
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), "News")
	}
	require.EqualValues(t, 2, calls.Load())
}

func TestTavilyAndLocalSearchCoexist(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/search":
			require.Equal(t, "Bearer local", r.Header.Get("Authorization"))
			_, _ = io.WriteString(w, `{"provider":"local"}`)
		case "/search":
			require.Equal(t, "Bearer tavily", r.Header.Get("Authorization"))
			_, _ = io.WriteString(w, `{"provider":"tavily","results":[],"usage":{"credits":1}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	_, engine, _ := setupTavilyGateway(t, server.URL, "tavily")
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"gpt-search":0}`))
	local := &model.Channel{Type: constant.ChannelTypeOpenAILocal, Name: "local", Key: "local", Models: "gpt-search", BaseURL: &server.URL, Group: "default", Status: common.ChannelStatusEnabled, AutoBan: common.GetPointer(0)}
	require.NoError(t, local.Insert())
	for input, provider := range map[string]string{`{"prompt":"hi"}`: "local", `{"model":"gpt-search","query":"hi","prompt":"hi"}`: "local", `{"query":"hi"}`: "tavily", `{"model":"tavily-search","query":"hi"}`: "tavily"} {
		w := requestTypeSafe(t, engine, "/v1/search", input, typeSafeGatewayKey)
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Equal(t, provider, gjson.Get(w.Body.String(), "provider").String())
	}
	w := requestTypeSafe(t, engine, "/v1/search", `{"model":"tavily-map","query":"hi"}`, typeSafeGatewayKey)
	require.Equal(t, 400, w.Code)
}

func TestTavilyKeyRotationAndDisabling(t *testing.T) {
	require.NoError(t, i18n.Init())
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		require.Equal(t, fmt.Sprintf("Bearer key%d", n), r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, `{"results":[],"usage":{"credits":1}}`)
	}))
	defer server.Close()
	db, engine, ch := setupTavilyGateway(t, server.URL, "key1\nkey2")
	ch.ChannelInfo = model.ChannelInfo{IsMultiKey: true, MultiKeySize: 2, MultiKeyMode: constant.MultiKeyModePolling}
	require.NoError(t, ch.Save())
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"tavily-search":0}`))
	for i := 0; i < 2; i++ {
		res := requestTypeSafe(t, engine, "/v1/search", `{"query":"hi"}`, typeSafeGatewayKey)
		require.Equal(t, 200, res.Code, res.Body.String())
	}
	assertTypeSafeQuota(t, db, 0)
	ch.Status = common.ChannelStatusManuallyDisabled
	require.NoError(t, ch.Save())
	require.NoError(t, ch.UpdateAbilities(db))
	w := requestTypeSafe(t, engine, "/v1/search", `{"query":"hi"}`, typeSafeGatewayKey)
	require.Equal(t, 503, w.Code, w.Body.String())
	require.EqualValues(t, 2, calls.Load())
}
