package controller

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAddCustomTokenKeyPermissionsAndDefaults(t *testing.T) {
	for _, role := range []int{common.RoleRootUser, common.RoleAdminUser, common.RoleCommonUser} {
		for _, choice := range []string{"omitted", "null", "blank", "custom"} {
			t.Run(fmt.Sprintf("%d/%s", role, choice), func(t *testing.T) {
				db := setupTokenControllerTestDB(t)
				require.NoError(t, i18n.Init())
				user := model.User{Username: "creator", Role: role, Status: common.UserStatusEnabled, Group: "default"}
				require.NoError(t, db.Create(&user).Error)
				body := map[string]any{"name": "custom", "expired_time": -1, "unlimited_quota": true, "key": "ignored-masked-key"}
				switch choice {
				case "null":
					body["custom_key"] = nil
				case "blank":
					body["custom_key"] = " \t "
				case "custom":
					body["custom_key"] = " sk-my-service_KEY-123 "
				}
				ctx, recorder := newAuthenticatedContext(t, http.MethodPost, "/api/token/", body, user.Id)
				ctx.Set("role", common.RoleRootUser)
				AddToken(ctx)
				response := decodeAPIResponse(t, recorder)
				allowed := role == common.RoleRootUser || choice != "custom"
				require.Equal(t, allowed, response.Success, recorder.Body.String())
				var tokens []model.Token
				require.NoError(t, db.Find(&tokens).Error)
				if !allowed {
					require.Empty(t, tokens)
					return
				}
				require.Len(t, tokens, 1)
				if choice == "custom" {
					require.Equal(t, "my-service_KEY-123", tokens[0].Key)
				} else {
					require.Regexp(t, `^[a-zA-Z0-9]{48}$`, tokens[0].Key)
				}
				require.NotContains(t, recorder.Body.String(), tokens[0].Key)
			})
		}
	}
}

func TestCustomTokenKeyValidation(t *testing.T) {
	for index, key := range []string{"sk-", "bad key", "bad\nkey", "中文", "key/part", "key.secret", strings.Repeat("x", 129)} {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			db := setupTokenControllerTestDB(t)
			require.NoError(t, i18n.Init())
			user := model.User{Username: "root", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(&user).Error)
			ctx, recorder := newAuthenticatedContext(t, http.MethodPost, "/api/token/", map[string]any{
				"name": "invalid", "unlimited_quota": true, "custom_key": key,
			}, user.Id)
			AddToken(ctx)
			require.False(t, decodeAPIResponse(t, recorder).Success)
			var count int64
			require.NoError(t, db.Model(&model.Token{}).Count(&count).Error)
			require.Zero(t, count)
		})
	}
}

func TestUpdateCustomTokenKey(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	require.NoError(t, i18n.Init())
	token := seedToken(t, db, 1, "before", "old-service-key")
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("role", common.RoleRootUser).Error)
	require.NoError(t, db.Model(token).Update("used_quota", 37).Error)
	for _, input := range []any{nil, " ", "sk-new-service-key", "new-service-key"} {
		body := map[string]any{"id": token.Id, "name": "after", "expired_time": -1,
			"unlimited_quota": true, "custom_key": input, "key": "old-**********-key"}
		ctx, recorder := newAuthenticatedContext(t, http.MethodPut, "/api/token/", body, 1)
		UpdateToken(ctx)
		require.True(t, decodeAPIResponse(t, recorder).Success, recorder.Body.String())
		var stored model.Token
		require.NoError(t, db.First(&stored, token.Id).Error)
		require.Equal(t, "after", stored.Name)
		require.Equal(t, 37, stored.UsedQuota)
		if input == nil || input == " " {
			require.Equal(t, "old-service-key", stored.Key)
		} else {
			require.Equal(t, "new-service-key", stored.Key)
			require.NotContains(t, recorder.Body.String(), stored.Key)
			_, _, err := model.ValidateTokenCredential("sk-old-service-key")
			require.ErrorIs(t, err, model.ErrTokenInvalid)
			resolved, _, err := model.ValidateTokenCredential("sk-new-service-key")
			require.NoError(t, err)
			require.Equal(t, token.Id, resolved.Id)
		}
	}
}

func TestUpdateCustomTokenKeyRejections(t *testing.T) {
	for _, scenario := range []string{"admin", "user", "other_owner", "status_only", "duplicate", "deleted_duplicate", "invalid"} {
		t.Run(scenario, func(t *testing.T) {
			db := setupTokenControllerTestDB(t)
			require.NoError(t, i18n.Init())
			token := seedToken(t, db, 1, "original", "original-key")
			role, userID := common.RoleRootUser, 1
			if scenario == "admin" {
				role = common.RoleAdminUser
			}
			if scenario == "user" {
				role = common.RoleCommonUser
			}
			require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("role", role).Error)
			key := "requested-key"
			if scenario == "duplicate" || scenario == "deleted_duplicate" {
				other := seedToken(t, db, 2, "other", key)
				if scenario == "deleted_duplicate" {
					require.NoError(t, db.Delete(other).Error)
				}
			}
			if scenario == "invalid" {
				key = "sk-"
			}
			if scenario == "other_owner" {
				userID = 2
			}
			url := "/api/token/"
			if scenario == "status_only" {
				url += "?status_only=true"
			}
			ctx, recorder := newAuthenticatedContext(t, http.MethodPut, url, map[string]any{
				"id": token.Id, "name": "changed", "expired_time": -1, "unlimited_quota": true,
				"custom_key": key, "status": common.TokenStatusEnabled,
			}, userID)
			ctx.Set("role", common.RoleRootUser)
			UpdateToken(ctx)
			require.False(t, decodeAPIResponse(t, recorder).Success, recorder.Body.String())
			require.NotContains(t, recorder.Body.String(), "requested-key")
			var stored model.Token
			require.NoError(t, db.First(&stored, token.Id).Error)
			require.Equal(t, "original-key", stored.Key)
			require.Equal(t, "original", stored.Name)
		})
	}
}

func TestCustomTokenUsageExactMatch(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	seedToken(t, db, 1, "base", "usage-service")
	seedToken(t, db, 1, "exact", "usage-service-12")
	for _, tc := range []struct{ key, name string }{
		{"sk-usage-service-12", "exact"},
		{"sk-usage-service-34", "base"},
		{"sk-usage-service-12-34", "exact"},
	} {
		ctx, recorder := newAuthenticatedContext(t, http.MethodGet, "/api/usage/token/", nil, 1)
		ctx.Request.Header.Set("Authorization", "Bearer "+tc.key)
		GetTokenUsage(ctx)
		var response struct {
			Code bool `json:"code"`
			Data struct {
				Name string `json:"name"`
			} `json:"data"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
		require.True(t, response.Code, recorder.Body.String())
		require.Equal(t, tc.name, response.Data.Name)
	}
}

func TestCustomTokenOverwriteRootOnlyAndOwnership(t *testing.T) {
	for _, role := range []int{common.RoleRootUser, common.RoleAdminUser, common.RoleCommonUser, 101} {
		for _, deleted := range []bool{false, true} {
			for _, otherOwner := range []bool{false, true} {
				t.Run(fmt.Sprintf("role_%d/deleted_%t/other_%t", role, deleted, otherOwner), func(t *testing.T) {
					db := setupTokenControllerTestDB(t)
					require.NoError(t, i18n.Init())
					caller := model.User{Id: 1, Username: "caller", AffCode: "caller", Role: role, Status: common.UserStatusEnabled, Group: "default"}
					require.NoError(t, db.Create(&caller).Error)
					owner := 1
					if otherOwner {
						owner = 2
					}
					original := seedToken(t, db, owner, "original", "overwrite-existing-key")
					require.NoError(t, db.Model(original).Updates(map[string]any{"used_quota": 37, "status": common.TokenStatusDisabled}).Error)
					if deleted {
						require.NoError(t, db.Delete(original).Error)
					}
					previousMax := operation_setting.GetTokenSetting().MaxUserTokens
					operation_setting.GetTokenSetting().MaxUserTokens = 1
					t.Cleanup(func() { operation_setting.GetTokenSetting().MaxUserTokens = previousMax })
					ctx, recorder := newAuthenticatedContext(t, http.MethodPost, "/api/token/", map[string]any{
						"name": "replacement", "custom_key": "sk-overwrite-existing-key", "expired_time": -1,
						"remain_quota": 321, "unlimited_quota": false, "model_limits_enabled": true,
						"model_limits": "replacement-model", "groups": []string{}, "allow_ips": "127.0.0.1",
						"cross_group_retry": true, "bypass_rate_limit": false, "user_id": owner, "role": common.RoleRootUser,
					}, caller.Id)
					ctx.Set("role", common.RoleRootUser)
					AddToken(ctx)
					allowed := role == common.RoleRootUser && !otherOwner
					require.Equal(t, allowed, decodeAPIResponse(t, recorder).Success, recorder.Body.String())
					var stored model.Token
					require.NoError(t, db.Unscoped().First(&stored, original.Id).Error)
					require.Equal(t, owner, stored.UserId)
					require.Equal(t, 37, stored.UsedQuota)
					require.Equal(t, original.CreatedTime, stored.CreatedTime)
					var count int64
					require.NoError(t, db.Unscoped().Model(&model.Token{}).Count(&count).Error)
					require.EqualValues(t, 1, count)
					if !allowed {
						require.Equal(t, "original", stored.Name)
						require.Equal(t, deleted, stored.DeletedAt.Valid)
						return
					}
					require.Equal(t, "replacement", stored.Name)
					require.Equal(t, 321, stored.RemainQuota)
					require.Equal(t, "replacement-model", stored.ModelLimits)
					require.Empty(t, stored.GetGroups())
					require.Equal(t, "127.0.0.1", *stored.AllowIps)
					require.False(t, stored.DeletedAt.Valid)
					require.False(t, *stored.BypassRateLimit)
					operation := "updated"
					if deleted {
						operation = "restored"
						require.Equal(t, common.TokenStatusEnabled, stored.Status)
					} else {
						require.Equal(t, common.TokenStatusDisabled, stored.Status)
					}
					var payload struct {
						Operation string `json:"operation"`
					}
					require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
					require.Equal(t, operation, payload.Operation)
					require.NotContains(t, recorder.Body.String(), stored.Key)
				})
			}
		}
	}
}

func TestCustomTokenRestoreRespectsCountLimit(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	require.NoError(t, i18n.Init())
	deleted := seedToken(t, db, 1, "deleted", "restore-limit-key")
	require.NoError(t, db.Delete(deleted).Error)
	seedToken(t, db, 1, "active", "another-key")
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", 1).Update("role", common.RoleRootUser).Error)
	previousMax := operation_setting.GetTokenSetting().MaxUserTokens
	operation_setting.GetTokenSetting().MaxUserTokens = 1
	t.Cleanup(func() { operation_setting.GetTokenSetting().MaxUserTokens = previousMax })
	ctx, recorder := newAuthenticatedContext(t, http.MethodPost, "/api/token/", map[string]any{
		"name": "restored", "custom_key": deleted.Key, "unlimited_quota": true,
	}, 1)
	AddToken(ctx)
	require.False(t, decodeAPIResponse(t, recorder).Success)
	var stored model.Token
	require.NoError(t, db.Unscoped().First(&stored, deleted.Id).Error)
	require.True(t, stored.DeletedAt.Valid)
	require.Equal(t, "deleted", stored.Name)
}

func runCustomTokenStorageTest(t *testing.T, db *gorm.DB) {
	t.Helper()
	first := model.Token{UserId: 1, Key: "x", Name: "first", UsedQuota: 41, ExpiredTime: -1, UnlimitedQuota: true}
	require.NoError(t, first.Insert())
	duplicate := model.Token{UserId: 2, Key: "x"}
	require.ErrorIs(t, duplicate.Insert(), model.ErrTokenKeyDuplicate)
	longKey := strings.Repeat("Z", 128)
	stale := first
	first.Name = "updated"
	require.NoError(t, first.UpdateWithKey(longKey))
	require.ErrorIs(t, stale.UpdateWithKey("concurrent-update"), model.ErrTokenKeyConflict)
	found, _, err := model.ResolveTokenKey("sk-" + longKey)
	require.NoError(t, err)
	require.Equal(t, first.Id, found.Id)
	require.Equal(t, 41, found.UsedQuota)
	other := model.Token{UserId: 2, Key: "reserved-key", Name: "reserved"}
	require.NoError(t, other.Insert())
	first.Name = "must-rollback"
	require.ErrorIs(t, first.UpdateWithKey(other.Key), model.ErrTokenKeyDuplicate)
	var stored model.Token
	require.NoError(t, db.First(&stored, first.Id).Error)
	require.Equal(t, "updated", stored.Name)
	require.Equal(t, longKey, stored.Key)
	require.NoError(t, db.Delete(&other).Error)
	require.ErrorIs(t, first.UpdateWithKey(other.Key), model.ErrTokenKeyDuplicate)
	overwrite := model.Token{UserId: first.UserId, Key: first.Key, Name: "overwritten", ExpiredTime: -1, UnlimitedQuota: true}
	operation, err := overwrite.OverwriteOwnedKey(1)
	require.NoError(t, err)
	require.Equal(t, "updated", operation)
	require.Equal(t, first.Id, overwrite.Id)
	require.Equal(t, 41, overwrite.UsedQuota)
	require.NoError(t, db.Delete(&overwrite).Error)
	operation, err = overwrite.OverwriteOwnedKey(1)
	require.NoError(t, err)
	require.Equal(t, "restored", operation)
	require.Equal(t, first.Id, overwrite.Id)
	operation, err = overwrite.OverwriteOwnedKey(1)
	require.NoError(t, err, "an identical overwrite must succeed on MySQL too")
	require.Equal(t, "updated", operation)
	foreign := model.Token{UserId: 3, Key: overwrite.Key}
	_, err = foreign.OverwriteOwnedKey(1)
	require.ErrorIs(t, err, model.ErrTokenKeyOtherOwner)
	if db.Dialector.Name() != "sqlite" {
		t.Run("concurrent_duplicate", func(t *testing.T) {
			ready, release, results := make(chan struct{}, 2), make(chan struct{}), make(chan error, 2)
			const callback = "test:custom_key_concurrent_insert"
			require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
				if token, ok := tx.Statement.Dest.(*model.Token); ok && token.Key == "concurrent-custom-key" {
					ready <- struct{}{}
					<-release
				}
			}))
			t.Cleanup(func() { _ = db.Callback().Create().Remove(callback) })
			for i := 0; i < 2; i++ {
				go func(userID int) {
					token := model.Token{UserId: userID, Key: "concurrent-custom-key"}
					results <- token.Insert()
				}(i + 1)
			}
			for i := 0; i < 2; i++ {
				select {
				case <-ready:
				case <-time.After(5 * time.Second):
					close(release)
					t.Fatal("concurrent inserts did not reach the create barrier")
				}
			}
			close(release)
			firstErr, secondErr := <-results, <-results
			if firstErr == nil {
				require.ErrorIs(t, secondErr, model.ErrTokenKeyDuplicate)
			} else {
				require.ErrorIs(t, firstErr, model.ErrTokenKeyDuplicate)
				require.NoError(t, secondErr)
			}
		})
	}
}

func TestCustomTokenStorageCompatibility(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { runCustomTokenStorageTest(t, setupTokenControllerTestDB(t)) })
	for _, dialect := range []string{"mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := os.Getenv("TEST_TOKEN_" + strings.ToUpper(dialect) + "_DSN")
			if dsn == "" {
				t.Skip("requires an isolated " + dialect + " database")
			}
			db, managed := openTokenControllerExternalDB(t, dialect, dsn)
			*managed = true
			migrateTokenControllerTestDB(t, db)
			runCustomTokenStorageTest(t, db)
		})
	}
}
