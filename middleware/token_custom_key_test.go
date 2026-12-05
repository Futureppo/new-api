package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCustomTokenKeyAuthEntrypoints(t *testing.T) {
	db := setupAuthMiddlewareTestDB(t)
	user := createAuthMiddlewareUser(t, common.UserStatusEnabled, "")
	require.NoError(t, db.Model(&user).Update("role", common.RoleRootUser).Error)
	token := model.Token{UserId: user.Id, Key: "my-service_key", ExpiredTime: -1, UnlimitedQuota: true}
	require.NoError(t, token.Insert())
	cases := []struct{ path, header, value string }{
		{"/v1/chat/completions", "Authorization", "Bearer sk-my-service_key"},
		{"/v1/chat/completions", "Authorization", "Bearer my-service_key"},
		{"/v1/messages", "x-api-key", "sk-my-service_key"},
		{"/v1/models", "x-api-key", "sk-my-service_key"},
		{"/v1beta/models/gemini:generateContent?key=sk-my-service_key", "", ""},
		{"/v1beta/models/gemini:generateContent", "x-goog-api-key", "sk-my-service_key"},
		{"/v1/realtime", "Sec-WebSocket-Protocol", "realtime, openai-insecure-api-key.sk-my-service_key"},
		{"/mj/submit", "mj-api-secret", "sk-my-service_key"},
	}
	for i, tc := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			router := gin.New()
			router.Use(TokenAuth())
			router.NoRoute(func(c *gin.Context) {
				require.Equal(t, token.Id, c.GetInt("token_id"))
				require.Equal(t, token.Key, c.GetString("token_key"))
				require.Empty(t, c.GetString("specific_channel_id"))
				c.Status(http.StatusOK)
			})
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.header != "" {
				req.Header.Set(tc.header, tc.value)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = req
			require.Equal(t, user.Id, getIPBanTokenUserId(ctx), "IP ban identity must agree with authentication")
		})
	}
}

func TestCustomTokenExactMatchAndChannelSuffix(t *testing.T) {
	db := setupAuthMiddlewareTestDB(t)
	user := createAuthMiddlewareUser(t, common.UserStatusEnabled, "")
	require.NoError(t, db.Model(&user).Update("role", common.RoleRootUser).Error)
	base := model.Token{UserId: user.Id, Key: "service-key", ExpiredTime: -1, UnlimitedQuota: true}
	exact := model.Token{UserId: user.Id, Key: "service-key-12", ExpiredTime: -1, UnlimitedQuota: true}
	require.NoError(t, base.Insert())
	require.NoError(t, exact.Insert())
	for _, tc := range []struct {
		credential string
		id         int
		channel    string
		status     int
	}{
		{"sk-service-key-12", exact.Id, "", http.StatusOK},
		{"sk-service-key-34", base.Id, "34", http.StatusOK},
		{"sk-service-key-12-34", exact.Id, "34", http.StatusOK},
		{"sk-service-key-unknown", 0, "", http.StatusUnauthorized},
		{"sk-service-key-12-34-extra", 0, "", http.StatusUnauthorized},
	} {
		t.Run(tc.credential, func(t *testing.T) {
			router := gin.New()
			router.GET("/", TokenAuth(), func(c *gin.Context) {
				require.Equal(t, tc.id, c.GetInt("token_id"))
				require.Equal(t, tc.channel, c.GetString("specific_channel_id"))
				c.Status(http.StatusOK)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer "+tc.credential)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			require.Equal(t, tc.status, response.Code, response.Body.String())
		})
	}
	for _, status := range []int{common.TokenStatusDisabled, common.TokenStatusExpired, common.TokenStatusExhausted} {
		require.NoError(t, db.Model(&exact).Update("status", status).Error)
		resolved, _, err := model.ValidateTokenCredential("sk-" + exact.Key)
		require.ErrorIs(t, err, model.ErrTokenInvalid)
		require.Equal(t, exact.Id, resolved.Id, "invalid exact match must not fall back to the base key")
	}
	// Read-only usage queries retain their existing support for inactive tokens.
	router := gin.New()
	router.GET("/", TokenAuthReadOnly(), func(c *gin.Context) {
		require.Equal(t, exact.Id, c.GetInt("token_id"))
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer sk-"+exact.Key)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	require.Equal(t, http.StatusOK, response.Code)
	// Permission to choose a channel still follows the account's current role.
	require.NoError(t, db.Model(&user).Update("role", common.RoleCommonUser).Error)
	router = gin.New()
	router.GET("/", TokenAuth(), func(c *gin.Context) { c.Status(http.StatusOK) })
	req.Header.Set("Authorization", "Bearer sk-service-key-34")
	response = httptest.NewRecorder()
	router.ServeHTTP(response, req)
	require.Equal(t, http.StatusForbidden, response.Code)
}
