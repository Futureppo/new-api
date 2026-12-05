package model

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func tokenCacheKey(key string) string {
	return "token:" + common.GenerateHMAC(key)
}

// Re-read after acquiring a fill ticket so a delayed snapshot writer cannot
// restore a credential that was rotated while its request was in flight.
func cacheSetToken(token Token) error {
	ticket := beginTokenCacheFill(token.Key)
	if ticket == "" {
		return fmt.Errorf("could not acquire token cache fill ticket")
	}
	var current Token
	err := DB.Session(&gorm.Session{Logger: logger.Discard}).
		Where("id = ?", token.Id).Where(map[string]interface{}{"key": token.Key}).First(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return finishTokenCacheFill(current, ticket)
}

func beginTokenCacheFill(key string) string {
	if !common.RedisEnabled {
		return ""
	}
	ticket := uuid.NewString()
	if err := common.RDB.Set(context.Background(), tokenCacheKey(key)+":fill", ticket,
		time.Duration(max(1, common.RedisKeyCacheSeconds()))*time.Second).Err(); err != nil {
		return ""
	}
	return ticket
}

var tokenCacheFillScript = redis.NewScript(`
if redis.call('GET', KEYS[2]) ~= ARGV[1] then return 0 end
if redis.call('EXISTS', KEYS[3]) == 1 then return 0 end
redis.call('DEL', KEYS[1])
redis.call('HSET', KEYS[1], unpack(ARGV, 3))
redis.call('EXPIRE', KEYS[1], ARGV[2])
redis.call('DEL', KEYS[2])
return 1
`)

func finishTokenCacheFill(token Token, ticket string) error {
	key := tokenCacheKey(token.Key)
	token.Clean()
	args := []interface{}{ticket, max(1, common.RedisKeyCacheSeconds())}
	value := reflect.ValueOf(token)
	for i := 0; i < value.NumField(); i++ {
		field := value.Type().Field(i)
		if field.Name == "DeletedAt" {
			continue
		}
		v := value.Field(i)
		var text string
		if v.Kind() == reflect.Ptr {
			if !v.IsNil() {
				text = fmt.Sprint(v.Elem().Interface())
			}
		} else {
			text = fmt.Sprint(v.Interface())
		}
		args = append(args, field.Name, text)
	}
	return tokenCacheFillScript.Run(context.Background(), common.RDB,
		[]string{key, key + ":fill", key + ":rotation"}, args...).Err()
}

var tokenKeyRotationScript = redis.NewScript(`
redis.call('SET', KEYS[3], '1', 'EX', ARGV[1])
redis.call('DEL', KEYS[1], KEYS[2], KEYS[4], KEYS[5])
if KEYS[3] ~= KEYS[6] then redis.call('DEL', KEYS[6]) end
return 1
`)

// Suppress cache reads/fills across the database commit. If final invalidation
// fails, the old credential still cannot be authenticated by a stale snapshot.
// This marker outlives every pre-rotation snapshot and fill ticket.
func guardTokenKeyRotation(oldKey, newKey string) error {
	oldCache, newCache := tokenCacheKey(oldKey), tokenCacheKey(newKey)
	return tokenKeyRotationScript.Run(context.Background(), common.RDB,
		[]string{oldCache, oldCache + ":fill", oldCache + ":rotation", newCache, newCache + ":fill", newCache + ":rotation"},
		max(1, common.RedisKeyCacheSeconds())*2).Err()
}

func invalidateTokenKeys(keys ...string) error {
	cacheKeys := make([]string, 0, len(keys)*2)
	for _, key := range keys {
		cacheKeys = append(cacheKeys, tokenCacheKey(key), tokenCacheKey(key)+":fill")
	}
	return common.RDB.Del(context.Background(), cacheKeys...).Err()
}

func cacheDeleteToken(key string) error {
	return invalidateTokenKeys(key)
}

var tokenCacheIncrementScript = redis.NewScript(`
redis.call('DEL', KEYS[2])
if redis.call('EXISTS', KEYS[3]) == 1 then return 0 end
if redis.call('HGET', KEYS[1], 'Id') ~= ARGV[3] then return 0 end
redis.call('HINCRBY', KEYS[1], ARGV[1], ARGV[2])
return 1
`)

func incrementCachedTokenQuota(id int, key string, increment int64) (int, error) {
	cacheKey := tokenCacheKey(key)
	// A late settlement must not recreate a partial credential hash.
	return tokenCacheIncrementScript.Run(context.Background(), common.RDB,
		[]string{cacheKey, cacheKey + ":fill", cacheKey + ":rotation"}, constant.TokenFiledRemainQuota, increment, id).Int()
}

func cacheIncrTokenQuotaForToken(id int, key string, increment int64) error {
	updated, err := incrementCachedTokenQuota(id, key, increment)
	if err != nil || updated != 0 {
		return err
	}
	// Rotation does not change the ledger's token ID. An old in-flight request
	// must adjust the current key's cache rather than resurrecting its old key.
	var current Token
	err = DB.Select("key").First(&current, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil || current.Key == key {
		return err
	}
	_, err = incrementCachedTokenQuota(id, current.Key, increment)
	return err
}

func cacheSetTokenField(key string, field string, value string) error {
	err := common.RedisHSetField(tokenCacheKey(key), field, value)
	if err != nil {
		return err
	}
	return nil
}

// CacheGetTokenByKey 从缓存中获取 token，如果缓存中不存在，则从数据库中获取
func cacheGetTokenByKey(key string) (*Token, error) {
	if !common.RedisEnabled {
		return nil, fmt.Errorf("redis is not enabled")
	}
	rotating, err := common.RDB.Exists(context.Background(), tokenCacheKey(key)+":rotation").Result()
	if err != nil {
		return nil, err
	}
	if rotating != 0 {
		return nil, fmt.Errorf("token key was rotated")
	}
	var token Token
	err = common.RedisHGetObj(tokenCacheKey(key), &token)
	if err != nil {
		return nil, err
	}
	if token.Id <= 0 || token.UserId <= 0 {
		return nil, fmt.Errorf("incomplete token cache")
	}
	token.Key = key
	return &token, nil
}
