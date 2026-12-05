package model

import (
	"errors"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

var (
	ErrCustomTokenKeyInvalid = errors.New("invalid custom token key")
	ErrTokenKeyDuplicate     = errors.New("token key already exists")
	ErrTokenKeyConflict      = errors.New("token key changed; reload before saving")
	ErrTokenSaveFailed       = errors.New("failed to save token")
	ErrTokenKeyCache         = errors.New("token saved, but key cache invalidation failed")
	ErrTokenKeyCachePrepare  = errors.New("could not invalidate key cache; token was not changed")
	ErrTokenKeyOtherOwner    = errors.New("token key belongs to another account")
	ErrTokenCountLimit       = errors.New("maximum token count reached")
	customTokenKeyPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
)

// NormalizeCustomTokenKey accepts a credential or its unprefixed body. An empty
// input means automatic generation on creation and no key change on update.
func NormalizeCustomTokenKey(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", nil
	}
	key := strings.TrimPrefix(input, "sk-")
	if !customTokenKeyPattern.MatchString(key) {
		return "", ErrCustomTokenKeyInvalid
	}
	return key, nil
}

// ResolveTokenKey gives an exact credential precedence over the optional
// -<channel ID> suffix. Only a missing record permits suffix resolution.
// Status/quota checks belong to the caller, after identity is resolved.
func ResolveTokenKey(credential string) (*Token, string, error) {
	key := strings.TrimPrefix(strings.TrimSpace(credential), "sk-")
	if key == "" {
		return nil, "", gorm.ErrRecordNotFound
	}
	token, err := GetTokenByKey(key, false)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return token, "", err
	}
	index := strings.LastIndexByte(key, '-')
	if index <= 0 || index == len(key)-1 {
		return nil, "", err
	}
	channelID := key[index+1:]
	for _, char := range channelID {
		if char < '0' || char > '9' {
			return nil, "", err
		}
	}
	token, err = GetTokenByKey(key[:index], false)
	return token, channelID, err
}

func ValidateTokenCredential(credential string) (*Token, string, error) {
	token, channelID, err := ResolveTokenKey(credential)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", ErrTokenInvalid
		}
		return nil, "", ErrDatabase
	}
	return token, channelID, validateTokenStatus(token)
}

// GetTokenForQuota preserves the quota cache for ordinary requests while
// following the stable token ID when a credential was rotated in flight.
func GetTokenForQuota(id int, key string) (*Token, error) {
	token, err := GetTokenByKey(key, false)
	if err == nil && token.Id == id {
		return token, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var current Token
	if err := DB.Select("key").First(&current, id).Error; err != nil {
		return nil, err
	}
	token, err = GetTokenByKey(current.Key, false)
	if err == nil && token.Id != id {
		return nil, ErrTokenKeyConflict
	}
	return token, err
}

// Token SQL errors can contain the credential. Keep them out of API responses
// and SQL traces, while distinguishing unique constraints on all three engines.
func tokenWriteError(err error) error {
	if err == nil {
		return nil
	}
	var mysqlErr *mysql.MySQLError
	var postgresErr *pgconn.PgError
	var sqliteErr interface{ Code() int }
	if errors.Is(err, gorm.ErrDuplicatedKey) ||
		(errors.As(err, &mysqlErr) && mysqlErr.Number == 1062) ||
		(errors.As(err, &postgresErr) && postgresErr.Code == "23505") ||
		(errors.As(err, &sqliteErr) && (sqliteErr.Code() == 2067 || sqliteErr.Code() == 1555)) {
		return ErrTokenKeyDuplicate
	}
	if errors.Is(err, ErrTokenKeyDuplicate) || errors.Is(err, ErrTokenKeyConflict) || errors.Is(err, ErrTokenKeyCachePrepare) ||
		errors.Is(err, ErrTokenKeyOtherOwner) || errors.Is(err, ErrTokenCountLimit) {
		return err
	}
	return ErrTokenSaveFailed
}

// OverwriteOwnedKey updates an existing credential without replacing its ID or
// accounting history. Callers must first enforce root-only custom-key access.
// A missing key returns an empty operation so creation can proceed normally.
func (token *Token) OverwriteOwnedKey(maxTokens int) (string, error) {
	operation := ""
	updated := *token
	err := DB.Session(&gorm.Session{Logger: logger.Discard}).Transaction(func(tx *gorm.DB) error {
		var existing Token
		err := tx.Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(map[string]interface{}{"key": token.Key}).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if existing.UserId != token.UserId {
			return ErrTokenKeyOtherOwner
		}
		operation = "updated"
		updated.Id, updated.Key = existing.Id, existing.Key
		updated.CreatedTime, updated.AccessedTime = existing.CreatedTime, existing.AccessedTime
		updated.UsedQuota, updated.Status = existing.UsedQuota, existing.Status
		updated.DeletedAt = gorm.DeletedAt{}
		if existing.DeletedAt.Valid {
			var count int64
			if err := tx.Model(&Token{}).Where("user_id = ?", token.UserId).Count(&count).Error; err != nil {
				return err
			}
			if count >= int64(maxTokens) {
				return ErrTokenCountLimit
			}
			operation = "restored"
			updated.Status = common.TokenStatusEnabled
		}
		columns := append(append([]string{}, tokenUpdateColumns...), "deleted_at")
		if err := tx.Unscoped().Model(&Token{}).Where("id = ? AND user_id = ?", existing.Id, token.UserId).
			Select(columns).Updates(&updated).Error; err != nil {
			return err
		}
		if common.RedisEnabled {
			if err := guardTokenKeyRotation(existing.Key, existing.Key); err != nil {
				return ErrTokenKeyCachePrepare
			}
		}
		return nil
	})
	if err != nil {
		return "", tokenWriteError(err)
	}
	if operation == "" {
		return "", nil
	}
	*token = updated
	if common.RedisEnabled {
		if err := invalidateTokenKeys(token.Key); err != nil {
			return operation, ErrTokenKeyCache
		}
		if err := common.RedisDelKey(tokenCacheKey(token.Key) + ":rotation"); err != nil {
			return operation, ErrTokenKeyCache
		}
	}
	return operation, nil
}

func checkTokenKeyAvailable(db *gorm.DB, key string, excludeID int) error {
	var count int64
	err := db.Unscoped().Model(&Token{}).
		Where(map[string]interface{}{"key": key}).Where("id <> ?", excludeID).Count(&count).Error
	if err != nil {
		return ErrTokenSaveFailed
	}
	if count != 0 {
		return ErrTokenKeyDuplicate
	}
	return nil
}

// UpdateWithKey changes the key and editable settings in one transaction. The
// original key acts as an optimistic guard against concurrent key rotation.
func (token *Token) UpdateWithKey(key string) error {
	if key == token.Key {
		return token.Update()
	}
	if commonKeyCol == "" {
		initCol()
	}
	oldKey := token.Key
	updated := *token
	updated.Key = key
	err := DB.Session(&gorm.Session{Logger: logger.Discard}).Transaction(func(tx *gorm.DB) error {
		if err := checkTokenKeyAvailable(tx, key, token.Id); err != nil {
			return err
		}
		columns := append(append([]string{}, tokenUpdateColumns...), "key")
		result := tx.Model(&Token{}).
			Where("id = ? AND user_id = ?", token.Id, token.UserId).
			Where(map[string]interface{}{"key": oldKey}).
			Select(columns).Updates(&updated)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrTokenKeyConflict
		}
		if common.RedisEnabled {
			if err := guardTokenKeyRotation(oldKey, key); err != nil {
				return ErrTokenKeyCachePrepare
			}
		}
		return nil
	})
	if err != nil {
		return tokenWriteError(err)
	}
	token.Key = key
	if common.RedisEnabled {
		// Clear both snapshots and pending fills together before reporting success.
		if err := invalidateTokenKeys(oldKey, key); err != nil {
			return ErrTokenKeyCache
		}
	}
	return nil
}
