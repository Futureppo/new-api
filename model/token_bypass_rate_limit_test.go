package model

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/require"
)

func TestTokenBypassRateLimitRedisCacheCompatibility(t *testing.T) {
	address := os.Getenv("TEST_RATE_LIMIT_REDIS_ADDR")
	if address == "" {
		t.Skip("set TEST_RATE_LIMIT_REDIS_ADDR to use an isolated Redis test server")
	}
	setupUserDisableTestDB(t)
	previousClient := common.RDB
	client := redis.NewClient(&redis.Options{Addr: address, DB: 11})
	require.NoError(t, client.Ping(context.Background()).Err())
	common.RDB, common.RedisEnabled = client, true
	t.Cleanup(func() { common.RDB = previousClient; common.RedisEnabled = false; _ = client.Close() })
	ctx := context.Background()
	user := User{Username: "bypass-cache", AffCode: "bypass-cache", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
	require.NoError(t, DB.Create(&user).Error)
	token := Token{UserId: user.Id, Key: "bypass-cache-" + common.GetUUID(), ExpiredTime: -1, UnlimitedQuota: true}
	require.NoError(t, token.Insert())
	t.Cleanup(func() { _ = cacheDeleteToken(token.Key); _ = invalidateUserCache(user.Id) })

	// Old user hashes have no role: they must be reloaded rather than defaulted.
	require.NoError(t, common.RedisHSetObj(getUserCacheKey(user.Id), user.ToBaseUser(), time.Minute))
	require.NoError(t, client.HDel(ctx, getUserCacheKey(user.Id), "Role").Err())
	_, err := cacheGetUserBase(user.Id)
	require.Error(t, err)
	owner, err := GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, common.RoleRootUser, owner.Role)
	require.Equal(t, "100", client.HGet(ctx, getUserCacheKey(user.Id), "Role").Val())

	// Old token hashes inherit the role default; explicit false survives a refresh.
	require.NoError(t, cacheSetToken(token))
	cacheKey := "token:" + common.GenerateHMAC(token.Key)
	require.NoError(t, client.HDel(ctx, cacheKey, "BypassRateLimit").Err())
	cached, err := cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	require.Nil(t, cached.BypassRateLimit)
	require.True(t, cached.ShouldBypassRateLimit(owner.Role))
	for _, flag := range []*bool{common.GetPointer(false), common.GetPointer(true), nil} {
		token.BypassRateLimit = flag
		require.NoError(t, token.Update())
		cached, err = cacheGetTokenByKey(token.Key)
		require.NoError(t, err)
		require.Equal(t, flag, cached.BypassRateLimit, "Update must refresh the cache before returning")
	}

	// A role change invalidates the old snapshot and any pending cache fill.
	stale := user
	ticket := beginUserCacheFill(user.Id)
	user.Role = common.RoleAdminUser
	require.NoError(t, user.Update(false))
	require.NoError(t, finishUserCacheFill(stale, ticket))
	owner, err = GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, common.RoleAdminUser, owner.Role)
	require.True(t, cached.ShouldBypassRateLimit(owner.Role))
	user.Role = common.RoleCommonUser
	require.NoError(t, user.Update(false))
	owner, err = GetUserCache(user.Id)
	require.NoError(t, err)
	require.Equal(t, common.RoleCommonUser, owner.Role)
	require.False(t, cached.ShouldBypassRateLimit(owner.Role))
}
