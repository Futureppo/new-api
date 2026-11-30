package middleware

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

func TestTokenAuthBypassRateLimitRequiresCurrentAdminRole(t *testing.T) {
	for _, role := range []int{common.RoleRootUser, common.RoleAdminUser, common.RoleCommonUser} {
		for _, flag := range []*bool{nil, common.GetPointer(false), common.GetPointer(true)} {
			flagName := "default"
			if flag != nil {
				flagName = strconv.FormatBool(*flag)
			}
			t.Run(fmt.Sprintf("role_%d/%s", role, flagName), func(t *testing.T) {
				db := setupAuthMiddlewareTestDB(t)
				user := createAuthMiddlewareUser(t, common.UserStatusEnabled, "")
				require.NoError(t, db.Model(&user).Update("role", role).Error)
				token := model.Token{UserId: user.Id, Key: "bypassauth", Status: common.TokenStatusEnabled,
					ExpiredTime: -1, UnlimitedQuota: true, BypassRateLimit: flag}
				require.NoError(t, db.Create(&token).Error)
				router := gin.New()
				router.GET("/", TokenAuth(), func(c *gin.Context) {
					c.JSON(http.StatusOK, gin.H{"bypass": c.GetBool(string(constant.ContextKeyTokenBypassRateLimit))})
				})
				check := func(want bool) {
					t.Helper()
					req := httptest.NewRequest(http.MethodGet, "/", nil)
					req.Header.Set("Authorization", "Bearer sk-"+token.Key)
					recorder := httptest.NewRecorder()
					router.ServeHTTP(recorder, req)
					require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
					var result struct {
						Bypass bool `json:"bypass"`
					}
					require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &result))
					require.Equal(t, want, result.Bypass)
				}
				check(role >= common.RoleAdminUser && (flag == nil || *flag))
				if role == common.RoleRootUser {
					require.NoError(t, db.Model(&user).Update("role", common.RoleAdminUser).Error)
					require.NoError(t, model.InvalidateUserCache(user.Id))
					check(flag == nil || *flag)
				}
				if role >= common.RoleAdminUser {
					require.NoError(t, db.Model(&user).Update("role", common.RoleCommonUser).Error)
					require.NoError(t, model.InvalidateUserCache(user.Id))
					check(false)
				}
			})
		}
	}
}

func TestTokenAuthBypassRateLimitPreservesTokenValidation(t *testing.T) {
	for _, restriction := range []string{"disabled", "expired", "quota", "ip"} {
		t.Run(restriction, func(t *testing.T) {
			db := setupAuthMiddlewareTestDB(t)
			user := createAuthMiddlewareUser(t, common.UserStatusEnabled, "")
			require.NoError(t, db.Model(&user).Update("role", common.RoleRootUser).Error)
			token := model.Token{UserId: user.Id, Key: "restrictedbypass", Status: common.TokenStatusEnabled,
				ExpiredTime: -1, UnlimitedQuota: true, BypassRateLimit: common.GetPointer(true)}
			switch restriction {
			case "disabled":
				token.Status = common.TokenStatusDisabled
			case "expired":
				token.ExpiredTime = common.GetTimestamp() - 1
			case "quota":
				token.UnlimitedQuota = false
			case "ip":
				token.AllowIps = common.GetPointer("10.0.0.1")
			}
			require.NoError(t, db.Create(&token).Error)
			router := gin.New()
			called := false
			router.GET("/", TokenAuth(), func(c *gin.Context) { called = true; c.Status(http.StatusOK) })
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer sk-"+token.Key)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			require.False(t, called)
			require.GreaterOrEqual(t, recorder.Code, 400, recorder.Body.String())
		})
	}
}

func TestModelRequestRateLimitBypassAndRestore(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			// The shared limiter keeps its Redis client for the process lifetime.
			// Use one client for all Redis scenarios in this test.
			var client *redis.Client
			if backend == "redis" {
				address := os.Getenv("TEST_RATE_LIMIT_REDIS_ADDR")
				if address == "" {
					t.Skip("set TEST_RATE_LIMIT_REDIS_ADDR to use an isolated Redis test server")
				}
				client = redis.NewClient(&redis.Options{Addr: address, DB: 12})
				require.NoError(t, client.Ping(context.Background()).Err())
				t.Cleanup(func() { _ = client.Close() })
			}
			for _, group := range []string{"", "bypass-test"} {
				for _, limit := range []string{"total", "success", "concurrency"} {
					t.Run(group+"/"+limit, func(t *testing.T) {
						var bypass atomic.Bool
						router, userID := setupModelRequestRateLimitTest(t, group, func(c *gin.Context) {
							common.SetContextKey(c, constant.ContextKeyTokenBypassRateLimit, bypass.Load())
							c.Next()
						})
						if client != nil {
							previousClient := common.RDB
							common.RDB, common.RedisEnabled = client, true
							t.Cleanup(func() { common.RDB = previousClient })
							keys := []string{fmt.Sprintf("rateLimit:%d", userID), fmt.Sprintf("rateLimit:MRRLS:%d", userID), modelRequestConcurrencyRedisKey(strconv.Itoa(userID))}
							require.NoError(t, client.Del(context.Background(), keys...).Err())
							t.Cleanup(func() { _ = client.Del(context.Background(), keys...).Err() })
						}
						total, success, concurrency := 0, 1000, 0
						switch limit {
						case "total":
							total = 1
						case "success":
							success = 1
						case "concurrency":
							concurrency = 1
						}
						setting.ModelRequestRateLimitCount = total
						setting.ModelRequestRateLimitSuccessCount = success
						setting.ModelRequestConcurrencyLimit = concurrency
						groupJSON := "{}"
						if group != "" {
							groupJSON = fmt.Sprintf(`{"%s":[%d,%d,%d]}`, group, total, success, concurrency)
							setting.ModelRequestRateLimitCount = 1000
							setting.ModelRequestRateLimitSuccessCount = 1000
							setting.ModelRequestConcurrencyLimit = 1000
						}
						require.NoError(t, setting.UpdateModelRequestRateLimitGroupByJSONString(groupJSON))
						request := func(want int) {
							t.Helper()
							recorder := httptest.NewRecorder()
							router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
							require.Equal(t, want, recorder.Code, recorder.Body.String())
						}
						if limit == "concurrency" {
							bypass.Store(true)
							entered, release, done := addBlockingHandler(router)
							waitForFirstModelRequest(t, entered)
							// A bypassed request must not occupy a slot for a limited token.
							bypass.Store(false)
							request(http.StatusOK)
							finishFirstModelRequest(t, release, done)
							var releaseSlot func()
							if client != nil {
								var allowed bool
								var err error
								releaseSlot, allowed, err = acquireRedisModelRequestConcurrency(context.Background(), client, strconv.Itoa(userID), 1, "occupied")
								require.NoError(t, err)
								require.True(t, allowed)
							} else {
								var allowed bool
								releaseSlot, allowed = acquireMemoryModelRequestConcurrency(strconv.Itoa(userID), 1)
								require.True(t, allowed)
							}
							defer releaseSlot()
							bypass.Store(true)
							request(http.StatusOK)
							bypass.Store(false)
							request(http.StatusTooManyRequests)
							return
						}
						router.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })
						bypass.Store(true)
						request(http.StatusOK)
						request(http.StatusOK)
						// Bypassed calls leave the limited token's first request available.
						bypass.Store(false)
						request(http.StatusOK)
						request(http.StatusTooManyRequests)
						bypass.Store(true)
						request(http.StatusOK)
						bypass.Store(false)
						request(http.StatusTooManyRequests)
					})
				}
			}
		})
	}
}
