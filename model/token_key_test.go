package model

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-redis/redis/v8"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCustomTokenKeyNormalization(t *testing.T) {
	for _, input := range []string{"a", "_", "service-key", strings.Repeat("A", 128)} {
		key, err := NormalizeCustomTokenKey(" sk-" + input + " \t")
		require.NoError(t, err)
		require.Equal(t, input, key)
	}
	for _, input := range []string{"sk-", strings.Repeat("A", 129), "bad key", "bad\nkey", "中文", "key/part"} {
		_, err := NormalizeCustomTokenKey(input)
		require.ErrorIs(t, err, ErrCustomTokenKeyInvalid)
	}
}

func TestTokenWriteErrorsDoNotExposeKeys(t *testing.T) {
	for _, err := range []error{
		&mysql.MySQLError{Number: 1062, Message: "duplicate secret-value"},
		&pgconn.PgError{Code: "23505", Detail: "duplicate secret-value"},
		gorm.ErrDuplicatedKey,
	} {
		require.ErrorIs(t, tokenWriteError(err), ErrTokenKeyDuplicate)
		require.NotContains(t, tokenWriteError(err).Error(), "secret-value")
	}
	setupUserDisableTestDB(t)
	first := Token{UserId: 1, Key: "secret-value"}
	require.NoError(t, first.Insert())
	duplicate := Token{UserId: 2, Key: first.Key}
	err := DB.Session(&gorm.Session{Logger: logger.Discard}).Create(&duplicate).Error
	require.Error(t, err)
	require.ErrorIs(t, tokenWriteError(err), ErrTokenKeyDuplicate)
	require.ErrorIs(t, tokenWriteError(errors.New("driver failure: secret-value")), ErrTokenSaveFailed)
}

func setupCustomTokenRedis(t *testing.T) *redis.Client {
	t.Helper()
	address := os.Getenv("TEST_TOKEN_REDIS_ADDR")
	if address == "" {
		t.Skip("set TEST_TOKEN_REDIS_ADDR to use an isolated Redis server")
	}
	setupUserDisableTestDB(t)
	oldClient, oldBatch := common.RDB, common.BatchUpdateEnabled
	client := redis.NewClient(&redis.Options{Addr: address, DB: 13, MaxRetries: -1})
	require.NoError(t, client.Ping(context.Background()).Err())
	common.RDB, common.RedisEnabled, common.BatchUpdateEnabled = client, true, false
	t.Cleanup(func() {
		common.RedisEnabled = false
		common.RDB = oldClient
		common.BatchUpdateEnabled = oldBatch
		_ = client.Close()
	})
	return client
}

func TestCustomTokenRotationRedisAndInFlightAccounting(t *testing.T) {
	client := setupCustomTokenRedis(t)
	oldKey, newKey := "old-"+common.GetUUID(), "new-"+common.GetUUID()
	token := Token{UserId: 1, Key: oldKey, ExpiredTime: -1, RemainQuota: 100, UsedQuota: 25}
	require.NoError(t, token.Insert())
	t.Cleanup(func() {
		_ = invalidateTokenKeys(oldKey, newKey)
		_ = client.Del(context.Background(), tokenCacheKey(oldKey)+":rotation").Err()
	})
	require.NoError(t, cacheSetToken(token))
	stale, staleTicket := token, beginTokenCacheFill(oldKey)
	require.NotEmpty(t, staleTicket)
	require.NoError(t, token.UpdateWithKey(newKey))
	require.NoError(t, finishTokenCacheFill(stale, staleTicket))
	require.NoError(t, cacheSetToken(stale), "late writer must not restore the old key")
	_, _, err := ValidateTokenCredential("sk-" + oldKey)
	require.ErrorIs(t, err, ErrTokenInvalid)
	current, _, err := ValidateTokenCredential("sk-" + newKey)
	require.NoError(t, err)
	require.Equal(t, token.Id, current.Id)
	require.Equal(t, 25, current.UsedQuota)
	// A request authenticated before rotation still settles against the same ID.
	require.NoError(t, DecreaseTokenQuota(token.Id, oldKey, 7))
	require.Eventually(t, func() bool {
		cached, err := cacheGetTokenByKey(newKey)
		return err == nil && cached.RemainQuota == 93
	}, 2*time.Second, 5*time.Millisecond)
	require.NoError(t, IncreaseTokenQuota(token.Id, oldKey, 2))
	require.Eventually(t, func() bool {
		cached, err := cacheGetTokenByKey(newKey)
		return err == nil && cached.RemainQuota == 95
	}, 2*time.Second, 5*time.Millisecond)
	var stored Token
	require.NoError(t, DB.First(&stored, token.Id).Error)
	require.Equal(t, 95, stored.RemainQuota)
	require.Equal(t, 30, stored.UsedQuota)
	require.EqualValues(t, 0, client.Exists(context.Background(), tokenCacheKey(oldKey)).Val())
	forQuota, err := GetTokenForQuota(token.Id, oldKey)
	require.NoError(t, err)
	require.Equal(t, token.Id, forQuota.Id)
	require.Equal(t, 95, forQuota.RemainQuota)
	// Reusing a released key for another token must not redirect late billing.
	other := Token{UserId: 2, Key: "other-" + common.GetUUID(), ExpiredTime: -1, RemainQuota: 200}
	require.NoError(t, other.Insert())
	otherOldKey := other.Key
	require.NoError(t, other.UpdateWithKey(oldKey))
	t.Cleanup(func() { _ = client.Del(context.Background(), tokenCacheKey(otherOldKey)+":rotation").Err() })
	require.NoError(t, cacheSetToken(other))
	require.NoError(t, cacheIncrTokenQuotaForToken(token.Id, oldKey, -3))
	otherCached, err := cacheGetTokenByKey(oldKey)
	require.NoError(t, err)
	require.Equal(t, 200, otherCached.RemainQuota)
	currentCached, err := cacheGetTokenByKey(newKey)
	require.NoError(t, err)
	require.Equal(t, 92, currentCached.RemainQuota)
	forQuota, err = GetTokenForQuota(token.Id, oldKey)
	require.NoError(t, err)
	require.Equal(t, token.Id, forQuota.Id)
}

type tokenRedisFailureHook struct {
	command string
	enabled bool
}

func (hook *tokenRedisFailureHook) BeforeProcess(ctx context.Context, cmd redis.Cmder) (context.Context, error) {
	if hook.enabled && (cmd.Name() == hook.command || hook.command == "script" && (cmd.Name() == "eval" || cmd.Name() == "evalsha")) {
		return ctx, errors.New("injected token cache failure")
	}
	return ctx, nil
}
func (*tokenRedisFailureHook) AfterProcess(context.Context, redis.Cmder) error { return nil }
func (*tokenRedisFailureHook) BeforeProcessPipeline(ctx context.Context, _ []redis.Cmder) (context.Context, error) {
	return ctx, nil
}
func (*tokenRedisFailureHook) AfterProcessPipeline(context.Context, []redis.Cmder) error { return nil }

func TestCustomTokenRotationRedisFailures(t *testing.T) {
	for _, command := range []string{"script", "del"} {
		t.Run(command, func(t *testing.T) {
			client := setupCustomTokenRedis(t)
			oldKey, newKey := "old-"+common.GetUUID(), "new-"+common.GetUUID()
			token := Token{UserId: 1, Key: oldKey, Name: "before", ExpiredTime: -1, UnlimitedQuota: true}
			require.NoError(t, token.Insert())
			require.NoError(t, cacheSetToken(token))
			hook := &tokenRedisFailureHook{command: command, enabled: true}
			client.AddHook(hook)
			t.Cleanup(func() {
				hook.enabled = false
				_ = invalidateTokenKeys(oldKey, newKey)
				_ = client.Del(context.Background(), tokenCacheKey(oldKey)+":rotation").Err()
			})
			token.Name = "after"
			err := token.UpdateWithKey(newKey)
			var stored Token
			require.NoError(t, DB.First(&stored, token.Id).Error)
			if command == "script" {
				require.ErrorIs(t, err, ErrTokenKeyCachePrepare)
				require.Equal(t, oldKey, stored.Key)
				require.Equal(t, "before", stored.Name)
			} else {
				require.ErrorIs(t, err, ErrTokenKeyCache)
				require.Equal(t, newKey, stored.Key)
				_, _, err = ValidateTokenCredential("sk-" + oldKey)
				require.ErrorIs(t, err, ErrTokenInvalid)
			}
		})
	}
}

func TestCustomTokenOverwriteRedis(t *testing.T) {
	client := setupCustomTokenRedis(t)
	key := "overwrite-" + common.GetUUID()
	original := Token{UserId: 1, Key: key, Name: "before", ExpiredTime: -1, RemainQuota: 100, UsedQuota: 25}
	require.NoError(t, original.Insert())
	t.Cleanup(func() {
		_ = invalidateTokenKeys(key)
		_ = client.Del(context.Background(), tokenCacheKey(key)+":rotation").Err()
	})
	require.NoError(t, cacheSetToken(original))
	staleTicket := beginTokenCacheFill(key)
	overwrite := Token{UserId: 1, Key: key, Name: "after", ExpiredTime: -1, RemainQuota: 300, ModelLimitsEnabled: true, ModelLimits: "updated-model"}
	operation, err := overwrite.OverwriteOwnedKey(1)
	require.NoError(t, err)
	require.Equal(t, "updated", operation)
	require.NoError(t, finishTokenCacheFill(original, staleTicket))
	require.NoError(t, cacheSetToken(original))
	current, err := cacheGetTokenByKey(key)
	require.NoError(t, err)
	require.Equal(t, "after", current.Name)
	require.Equal(t, 300, current.RemainQuota)
	require.Equal(t, 25, current.UsedQuota)
	require.Equal(t, "updated-model", current.ModelLimits)
	require.NoError(t, DB.Delete(&overwrite).Error)
	overwrite.Name = "restored"
	operation, err = overwrite.OverwriteOwnedKey(1)
	require.NoError(t, err)
	require.Equal(t, "restored", operation)
	current, _, err = ValidateTokenCredential("sk-" + key)
	require.NoError(t, err)
	require.Equal(t, "restored", current.Name)
	require.Equal(t, original.Id, current.Id)
	require.Equal(t, 25, current.UsedQuota)
}

func TestCustomTokenOverwriteCacheFailures(t *testing.T) {
	for _, command := range []string{"script", "del"} {
		t.Run(command, func(t *testing.T) {
			client := setupCustomTokenRedis(t)
			key := "overwrite-failure-" + common.GetUUID()
			original := Token{UserId: 1, Key: key, Name: "before", ExpiredTime: -1, UnlimitedQuota: true}
			require.NoError(t, original.Insert())
			require.NoError(t, cacheSetToken(original))
			hook := &tokenRedisFailureHook{command: command, enabled: true}
			client.AddHook(hook)
			t.Cleanup(func() {
				hook.enabled = false
				_ = invalidateTokenKeys(key)
				_ = client.Del(context.Background(), tokenCacheKey(key)+":rotation").Err()
			})
			overwrite := Token{UserId: 1, Key: key, Name: "after", ExpiredTime: -1, UnlimitedQuota: true}
			_, err := overwrite.OverwriteOwnedKey(1)
			var stored Token
			require.NoError(t, DB.First(&stored, original.Id).Error)
			if command == "script" {
				require.ErrorIs(t, err, ErrTokenKeyCachePrepare)
				require.Equal(t, "before", stored.Name)
			} else {
				require.ErrorIs(t, err, ErrTokenKeyCache)
				current, _, err := ValidateTokenCredential("sk-" + key)
				require.NoError(t, err)
				require.Equal(t, "after", current.Name)
			}
		})
	}
}
