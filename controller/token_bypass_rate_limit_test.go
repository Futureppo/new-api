package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAddTokenBypassRateLimitDefaultsAndPermissions(t *testing.T) {
	for _, role := range []int{common.RoleRootUser, common.RoleAdminUser, common.RoleCommonUser} {
		for _, choice := range []string{"omitted", "null", "false", "true"} {
			t.Run(fmt.Sprintf("role_%d/%s", role, choice), func(t *testing.T) {
				db := setupTokenControllerTestDB(t)
				require.NoError(t, i18n.Init())
				user := model.User{Username: "creator", Role: role, Status: common.UserStatusEnabled, Group: "default"}
				require.NoError(t, db.Create(&user).Error)
				body := map[string]any{"name": "new-token", "expired_time": -1, "unlimited_quota": true}
				switch choice {
				case "null":
					body["bypass_rate_limit"] = nil
				case "false", "true":
					body["bypass_rate_limit"] = choice == "true"
				}
				ctx, recorder := newAuthenticatedContext(t, http.MethodPost, "/api/token/", body, user.Id)
				// The request/session role must not grant permission independently of the DB.
				ctx.Set("role", common.RoleRootUser)
				AddToken(ctx)
				response := decodeAPIResponse(t, recorder)
				allowed := role >= common.RoleAdminUser || choice != "true"
				require.Equal(t, allowed, response.Success, recorder.Body.String())
				if !allowed {
					var count int64
					require.NoError(t, db.Model(&model.Token{}).Count(&count).Error)
					require.Zero(t, count)
					return
				}
				var responseToken tokenResponseItem
				require.NoError(t, common.Unmarshal(response.Data, &responseToken))
				expected := role >= common.RoleAdminUser && choice != "false"
				require.Equal(t, expected, responseToken.BypassRateLimit)
				var stored model.Token
				require.NoError(t, db.First(&stored, responseToken.ID).Error)
				require.NotNil(t, stored.BypassRateLimit)
				require.Equal(t, expected, *stored.BypassRateLimit)
			})
		}
	}
}

func TestUpdateTokenBypassRateLimitPreservesExplicitChoice(t *testing.T) {
	for _, role := range []int{common.RoleRootUser, common.RoleAdminUser} {
		t.Run(strconv.Itoa(role), func(t *testing.T) {
			testUpdateTokenBypassRateLimitPreservesExplicitChoice(t, role)
		})
	}
}

func testUpdateTokenBypassRateLimitPreservesExplicitChoice(t *testing.T, role int) {
	t.Helper()
	db := setupTokenControllerTestDB(t)
	token := seedToken(t, db, 1, "editable", "bypass-edit-token")
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("role", role).Error)
	steps := []struct {
		name       string
		choice     any
		include    bool
		statusOnly bool
		want       *bool
	}{
		{"legacy_omitted", nil, false, false, nil},
		{"disable", false, true, false, common.GetPointer(false)},
		{"omitted_preserves_false", nil, false, false, common.GetPointer(false)},
		{"null_preserves_false", nil, true, false, common.GetPointer(false)},
		{"status_only_preserves_false", true, true, true, common.GetPointer(false)},
		{"enable", true, true, false, common.GetPointer(true)},
		{"null_preserves_true", nil, true, false, common.GetPointer(true)},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			body := map[string]any{"id": token.Id, "name": "edited", "expired_time": -1, "unlimited_quota": true}
			if step.include {
				body["bypass_rate_limit"] = step.choice
			}
			url := "/api/token/"
			if step.statusOnly {
				url += "?status_only=true"
				body["status"] = common.TokenStatusEnabled
			}
			ctx, recorder := newAuthenticatedContext(t, http.MethodPut, url, body, 1)
			UpdateToken(ctx)
			response := decodeAPIResponse(t, recorder)
			require.True(t, response.Success, recorder.Body.String())
			var stored model.Token
			require.NoError(t, db.First(&stored, token.Id).Error)
			require.Equal(t, step.want, stored.BypassRateLimit)
			var returned tokenResponseItem
			require.NoError(t, common.Unmarshal(response.Data, &returned))
			require.Equal(t, step.want == nil || *step.want, returned.BypassRateLimit)
		})
	}
}

func TestTokenBypassRateLimitResponsesAndUpdatePermissions(t *testing.T) {
	for _, role := range []int{common.RoleRootUser, common.RoleAdminUser, common.RoleCommonUser} {
		t.Run(strconv.Itoa(role), func(t *testing.T) {
			db := setupTokenControllerTestDB(t)
			require.NoError(t, i18n.Init())
			token := seedToken(t, db, 1, "legacy", "legacy-bypass-key")
			require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("role", role).Error)
			for _, endpoint := range []string{"detail", "list", "search"} {
				ctx, recorder := newAuthenticatedContext(t, http.MethodGet, "/api/token/?keyword=legacy", nil, 1)
				ctx.Set("role", common.RoleRootUser)
				switch endpoint {
				case "detail":
					ctx.Params = gin.Params{{Key: "id", Value: strconv.Itoa(token.Id)}}
					GetToken(ctx)
				case "list":
					GetAllTokens(ctx)
				case "search":
					SearchTokens(ctx)
				}
				response := decodeAPIResponse(t, recorder)
				require.True(t, response.Success, recorder.Body.String())
				var returned tokenResponseItem
				if endpoint == "detail" {
					require.NoError(t, common.Unmarshal(response.Data, &returned))
				} else {
					var page tokenPageResponse
					require.NoError(t, common.Unmarshal(response.Data, &page))
					require.Len(t, page.Items, 1)
					returned = page.Items[0]
				}
				require.Equal(t, role >= common.RoleAdminUser, returned.BypassRateLimit, endpoint)
			}
			body := map[string]any{"id": token.Id, "name": "changed", "expired_time": -1, "unlimited_quota": true, "bypass_rate_limit": true}
			ctx, recorder := newAuthenticatedContext(t, http.MethodPut, "/api/token/", body, 1)
			ctx.Set("role", common.RoleRootUser)
			UpdateToken(ctx)
			require.Equal(t, role >= common.RoleAdminUser, decodeAPIResponse(t, recorder).Success, recorder.Body.String())
			var stored model.Token
			require.NoError(t, db.First(&stored, token.Id).Error)
			if role < common.RoleAdminUser {
				require.Nil(t, stored.BypassRateLimit)
				require.Equal(t, "legacy", stored.Name)
			}
		})
	}
}
