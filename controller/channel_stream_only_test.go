package controller

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const streamOnlyChat = `{"model":"gpt-6-luna","messages":[{"role":"user","content":"hello"}]}`
const streamOnlyMessage = "管理员已禁用非流式请求使用当前模型"

func TestChannelStreamOnlySaveAndReload(t *testing.T) {
	db := openChannelRetryControllerTestDB(t)
	ch := model.Channel{Type: constant.ChannelTypeOpenAI, Name: "stream-only", Key: "test-key", Models: "gpt-test", Group: "default", Status: common.ChannelStatusEnabled}
	callKiloChannelMutation(t, http.MethodPost, AddChannelRequest{Mode: "single", Channel: &ch}, AddChannel)
	var saved model.Channel
	require.NoError(t, db.Where("name = ?", ch.Name).First(&saved).Error)
	require.False(t, saved.GetSetting().StreamOnly)
	common.MemoryCacheEnabled = true
	t.Cleanup(func() { common.MemoryCacheEnabled = false })
	model.InitChannelCache()
	for _, enabled := range []bool{true, false} {
		callKiloChannelMutation(t, http.MethodPut, gin.H{
			"id": saved.Id, "setting": fmt.Sprintf(`{"stream_only":%t,"show_error_details":true}`, enabled),
		}, UpdateChannel)
		require.NoError(t, db.First(&saved, saved.Id).Error)
		require.Equal(t, enabled, saved.GetSetting().StreamOnly)
		cached, err := model.CacheGetChannel(saved.Id)
		require.NoError(t, err)
		require.Equal(t, enabled, cached.GetSetting().StreamOnly)
		require.True(t, cached.GetSetting().ShowErrorDetails)
	}
}

func TestChannelStreamOnlyGateway(t *testing.T) {
	initPlaygroundTestColumns(t)
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		if gjson.GetBytes(body, "stream").Bool() {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: "+`{"id":"s","object":"chat.completion.chunk","model":"gpt-6-luna","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`+"\n\ndata: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"s","object":"chat.completion","model":"gpt-6-luna","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`)
	}))
	defer upstream.Close()
	db, engine, ch := setupDecisionsGateway(t, upstream.URL)
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 10
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	ch.DailySuccessLimit = 1
	ch.AutoBan = common.GetPointer(1)
	ch.ParamOverride = common.GetPointer(`{"stream":true}`)
	rpm := &dto.ChannelRPMProtectionSettings{Enabled: true, RPMLimit: 1, ProtectionThresholdPercent: 60, RampMinutes: 5}
	service.ResetChannelRPMState(ch.Id)
	t.Cleanup(func() { service.ResetChannelRPMState(ch.Id) })
	for _, showDetails := range []bool{false, true} {
		ch.SetSetting(dto.ChannelSettings{StreamOnly: true, ShowErrorDetails: showDetails, PassThroughBodyEnabled: showDetails, RPMProtection: rpm})
		require.NoError(t, ch.Save())
		for _, key := range []string{typeSafeGatewayKey, fmt.Sprintf("%s-%d", typeSafeGatewayKey, ch.Id)} {
			for _, body := range []string{streamOnlyChat, strings.TrimSuffix(streamOnlyChat, "}") + `,"stream":false}`} {
				w := requestTypeSafe(t, engine, "/v1/chat/completions", body, key)
				require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
				require.JSONEq(t, `{"error":{"message":"管理员已禁用非流式请求使用当前模型","code":"channel_stream_only","type":"invalid_request_error"}}`, w.Body.String())
			}
		}
	}
	pgBody := `{"model":"gpt-6-luna","group":"default","native":true,"stream":false,"body":` + streamOnlyChat + `}`
	w := requestTypeSafe(t, playgroundTestRouter(), "/pg/protocol/"+string(constant.EndpointTypeOpenAI), pgBody, "")
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	require.Equal(t, streamOnlyMessage, gjson.Get(w.Body.String(), "error.message").String())
	require.Zero(t, calls.Load())
	assertTypeSafeQuota(t, db, 0)
	var saved model.Channel
	require.NoError(t, db.First(&saved, ch.Id).Error)
	require.Equal(t, common.ChannelStatusEnabled, saved.Status)
	require.Zero(t, saved.DailySuccessCount)
	var count int64
	require.NoError(t, db.Model(&model.WalletCharge{}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Model(&model.Log{}).Count(&count).Error)
	require.Zero(t, count)

	// The first real stream must still have both its RPM and daily allowance.
	ch.ParamOverride = nil
	ch.SetSetting(dto.ChannelSettings{StreamOnly: true, RPMProtection: rpm})
	require.NoError(t, ch.Save())
	w = requestTypeSafe(t, engine, "/v1/chat/completions", strings.TrimSuffix(streamOnlyChat, "}")+`,"stream":true}`, typeSafeGatewayKey)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "hello")
	require.EqualValues(t, 1, calls.Load())

	ch.DailySuccessLimit = 0
	ch.SetSetting(dto.ChannelSettings{StreamOnly: true})
	require.NoError(t, ch.Save())
	result := testChannel(ch, "gpt-6-luna", string(constant.EndpointTypeOpenAI), shouldUseStreamForAutomaticChannelTest(ch))
	require.NoError(t, result.localErr)
	require.Nil(t, result.newAPIError)
	require.EqualValues(t, 2, calls.Load())
	ch.SetSetting(dto.ChannelSettings{})
	require.NoError(t, ch.Save())
	w = requestTypeSafe(t, engine, "/v1/chat/completions", streamOnlyChat, typeSafeGatewayKey)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.EqualValues(t, 3, calls.Load())
}

func TestChannelStreamOnlyStopsRetryAndRefunds(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":{"type":"server_error","message":"busy"}}`)
	}))
	defer upstream.Close()
	db, engine, first := setupDecisionsGateway(t, upstream.URL)
	common.RetryTimes = 3
	first.Priority = common.GetPointer(int64(10))
	require.NoError(t, first.Save())
	require.NoError(t, first.UpdateAbilities(db))
	for _, priority := range []int64{5, 1} {
		ch := &model.Channel{Type: constant.ChannelTypeOpenAI, Name: fmt.Sprint(priority), Key: "test-key", BaseURL: &upstream.URL,
			Models: first.Models, Group: first.Group, Priority: &priority, Status: common.ChannelStatusEnabled}
		ch.SetSetting(dto.ChannelSettings{StreamOnly: priority == 5})
		require.NoError(t, ch.Insert())
	}
	w := requestTypeSafe(t, engine, "/v1/chat/completions", streamOnlyChat, typeSafeGatewayKey)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	require.Equal(t, streamOnlyMessage, gjson.Get(w.Body.String(), "error.message").String())
	require.EqualValues(t, 1, calls.Load())
	assertTypeSafeQuota(t, db, 0)
	first.SetSetting(dto.ChannelSettings{StreamOnly: true})
	require.NoError(t, first.Save())
	w = requestTypeSafe(t, engine, "/v1/chat/completions", streamOnlyChat, typeSafeGatewayKey)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	require.EqualValues(t, 1, calls.Load())
}

func TestChannelStreamOnlyNonStreamingEndpoints(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer upstream.Close()
	db, engine, ch := setupDecisionsGateway(t, upstream.URL)
	ch.SetSetting(dto.ChannelSettings{StreamOnly: true})
	ch.Models += ",mj_imagine,swap_face"
	require.NoError(t, ch.Save())
	require.NoError(t, ch.UpdateAbilities(db))
	for path, format := range map[string]types.RelayFormat{
		"/v1/messages": types.RelayFormatClaude, "/v1beta/models/*path": types.RelayFormatGemini,
		"/v1/embeddings": types.RelayFormatEmbedding, "/v1/rerank": types.RelayFormatRerank,
		"/v1/images/generations": types.RelayFormatOpenAIImage, "/v1/audio/speech": types.RelayFormatOpenAIAudio,
	} {
		engine.POST(path, func(c *gin.Context) { Relay(c, format) })
	}
	engine.POST("/v1/videos", RelayTask)
	engine.POST("/v1/videos/:video_id/remix", RelayTask)
	engine.GET("/v1/video/generations/:task_id", RelayTaskFetch)
	engine.POST("/mj/submit/imagine", RelayMidjourney)
	engine.POST("/mj/submit/change", RelayMidjourney)
	engine.POST("/mj/insight-face/swap", RelayMidjourney)
	require.NoError(t, db.AutoMigrate(&model.Task{}, &model.Midjourney{}))
	require.NoError(t, db.Create(&model.Task{UserId: 1, TaskID: "original", ChannelId: ch.Id, Properties: model.Properties{OriginModelName: "gpt-6-luna"}}).Error)
	require.NoError(t, db.Create(&model.Midjourney{UserId: 1, MjId: "original", Status: "SUCCESS", ChannelId: ch.Id}).Error)
	other := &model.Channel{Type: constant.ChannelTypeMidjourney, Name: "other", Key: "other", BaseURL: &upstream.URL, Models: "mj_upscale", Group: "default", Status: common.ChannelStatusEnabled}
	require.NoError(t, other.Insert())
	for _, tc := range []struct{ path, body, field string }{
		{"/v1/responses", `{"model":"gpt-6-luna","input":"hi"}`, "error.message"},
		{"/v1/messages", streamOnlyChat, "error.message"},
		{"/v1beta/models/gpt-6-luna:generateContent", `{"contents":[{"parts":[{"text":"hi"}]}]}`, "error.message"},
		{"/v1/embeddings", `{"model":"gpt-6-luna","input":"hi","stream":true}`, "error.message"},
		{"/v1/rerank", `{"model":"gpt-6-luna","query":"hi","documents":["hi"]}`, "error.message"},
		{"/v1/images/generations", `{"model":"gpt-6-luna","prompt":"hi"}`, "error.message"},
		{"/v1/audio/speech", `{"model":"gpt-6-luna","input":"hi"}`, "error.message"},
		{"/v1/videos", `{"model":"gpt-6-luna","stream":true}`, "message"},
		{"/v1/videos/original/remix", `{}`, "message"},
		{"/mj/submit/imagine", `{"prompt":"hi"}`, "description"},
		{"/mj/insight-face/swap", `{"sourceBase64":"a","targetBase64":"b"}`, "description"},
		{"/mj/submit/change", `{"taskId":"original","action":"UPSCALE","index":1}`, "description"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := requestTypeSafe(t, engine, tc.path, tc.body, typeSafeGatewayKey)
			require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
			require.Equal(t, streamOnlyMessage, gjson.Get(w.Body.String(), tc.field).String())
			if tc.path == "/v1/messages" {
				require.Equal(t, "error", gjson.Get(w.Body.String(), "type").String())
				require.Equal(t, "permission_error", gjson.Get(w.Body.String(), "error.type").String())
			}
		})
	}
	fetch := httptest.NewRequest(http.MethodGet, "/v1/video/generations/original", nil)
	fetch.Header.Set("Authorization", "Bearer "+typeSafeGatewayKey)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, fetch)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "original", gjson.Get(w.Body.String(), "data.task_id").String())
	require.Zero(t, calls.Load())
	assertTypeSafeQuota(t, db, 0)
}
