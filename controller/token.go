package controller

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

type tokenRequest struct {
	model.Token
	Group     *string   `json:"group"`
	Groups    *[]string `json:"groups"`
	CustomKey *string   `json:"custom_key"`
}

func requestedCustomTokenKey(c *gin.Context, input *string, role int, statusOnly bool) (string, bool) {
	if input == nil || strings.TrimSpace(*input) == "" {
		return "", true
	}
	if role != common.RoleRootUser {
		common.ApiErrorI18n(c, i18n.MsgAuthInsufficientPrivilege)
		return "", false
	}
	if statusOnly {
		common.ApiErrorI18n(c, i18n.MsgTokenKeyStatusOnly)
		return "", false
	}
	key, err := model.NormalizeCustomTokenKey(*input)
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgTokenCustomKeyInvalid)
		return "", false
	}
	return key, true
}

func tokenWriteAPIError(c *gin.Context, err error) {
	key := i18n.MsgTokenSaveFailed
	switch {
	case errors.Is(err, model.ErrTokenKeyDuplicate):
		key = i18n.MsgTokenKeyDuplicate
	case errors.Is(err, model.ErrTokenKeyConflict):
		key = i18n.MsgTokenKeyConflict
	case errors.Is(err, model.ErrTokenKeyCache):
		key = i18n.MsgTokenKeyCache
	case errors.Is(err, model.ErrTokenKeyCachePrepare):
		key = i18n.MsgTokenKeyCachePrepare
	case errors.Is(err, model.ErrTokenKeyOtherOwner):
		key = i18n.MsgTokenKeyOtherOwner
	case errors.Is(err, model.ErrTokenCountLimit):
		common.ApiErrorI18n(c, i18n.MsgTokenCountLimit, map[string]any{"Max": operation_setting.GetMaxUserTokens()})
		return
	}
	common.ApiErrorI18n(c, key)
}

type tokenResponse struct {
	*model.Token
	Groups          []string `json:"groups"`
	BypassRateLimit bool     `json:"bypass_rate_limit"`
}

func buildMaskedTokenResponse(token *model.Token, ownerRole int) *tokenResponse {
	if token == nil {
		return nil
	}
	maskedToken := *token
	maskedToken.Key = token.GetMaskedKey()
	return &tokenResponse{
		Token:           &maskedToken,
		Groups:          token.GetGroups(),
		BypassRateLimit: token.ShouldBypassRateLimit(ownerRole),
	}
}

func buildMaskedTokenResponses(tokens []*model.Token, ownerRole int) []*tokenResponse {
	maskedTokens := make([]*tokenResponse, 0, len(tokens))
	for _, token := range tokens {
		maskedTokens = append(maskedTokens, buildMaskedTokenResponse(token, ownerRole))
	}
	return maskedTokens
}

func requestedTokenGroups(groups *[]string, group *string) []string {
	if groups != nil {
		return model.NormalizeTokenGroups(*groups)
	}
	if group != nil {
		return model.NormalizeTokenGroups([]string{*group})
	}
	return []string{}
}

func validateUserTokenGroups(userGroup string, groups []string) error {
	if len(groups) > 1 {
		for _, group := range groups {
			if group == "auto" {
				return fmt.Errorf("auto 分组不能与其他分组同时选择")
			}
		}
	}
	for _, group := range groups {
		if !service.GroupInUserUsableGroups(userGroup, group) {
			return fmt.Errorf("无权访问 %s 分组", group)
		}
		if group != "auto" && !ratio_setting.ContainsGroupRatio(group) {
			return fmt.Errorf("分组 %s 已被弃用", group)
		}
	}
	return nil
}

func getValidatedTokenGroups(userGroup string, groups []string) ([]string, error) {
	groups = model.NormalizeTokenGroups(groups)
	if err := validateUserTokenGroups(userGroup, groups); err != nil {
		return nil, err
	}
	return groups, nil
}

func GetAllTokens(c *gin.Context) {
	userId := c.GetInt("id")
	user, err := model.GetUserCache(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo := common.GetPageQuery(c)
	tokens, err := model.GetAllUserTokens(userId, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	total, _ := model.CountUserTokens(userId)
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(buildMaskedTokenResponses(tokens, user.Role))
	common.ApiSuccess(c, pageInfo)
}

func SearchTokens(c *gin.Context) {
	userId := c.GetInt("id")
	user, err := model.GetUserCache(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	keyword := c.Query("keyword")
	token := c.Query("token")

	pageInfo := common.GetPageQuery(c)

	tokens, total, err := model.SearchUserTokens(userId, keyword, token, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(buildMaskedTokenResponses(tokens, user.Role))
	common.ApiSuccess(c, pageInfo)
}

func GetToken(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	userId := c.GetInt("id")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token, err := model.GetTokenByIds(id, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	user, err := model.GetUserCache(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, buildMaskedTokenResponse(token, user.Role))
}

func GetTokenKey(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	userId := c.GetInt("id")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token, err := model.GetTokenByIds(id, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"key": token.GetFullKey(),
	})
}

func GetTokenStatus(c *gin.Context) {
	tokenId := c.GetInt("token_id")
	userId := c.GetInt("id")
	token, err := model.GetTokenByIds(tokenId, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	expiredAt := token.ExpiredTime
	if expiredAt == -1 {
		expiredAt = 0
	}
	c.JSON(http.StatusOK, gin.H{
		"object":          "credit_summary",
		"total_granted":   token.RemainQuota,
		"total_used":      0, // not supported currently
		"total_available": token.RemainQuota,
		"expires_at":      expiredAt * 1000,
	})
}

func GetTokenUsage(c *gin.Context) {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "No Authorization header",
		})
		return
	}

	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success": false,
			"message": "Invalid Bearer token",
		})
		return
	}
	tokenKey := parts[1]

	token, _, err := model.ResolveTokenKey(tokenKey)
	if err != nil {
		common.SysError("failed to get token by key: " + err.Error())
		common.ApiErrorI18n(c, i18n.MsgTokenGetInfoFailed)
		return
	}

	expiredAt := token.ExpiredTime
	if expiredAt == -1 {
		expiredAt = 0
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    true,
		"message": "ok",
		"data": gin.H{
			"object":               "token_usage",
			"name":                 token.Name,
			"total_granted":        token.RemainQuota + token.UsedQuota,
			"total_used":           token.UsedQuota,
			"total_available":      token.RemainQuota,
			"unlimited_quota":      token.UnlimitedQuota,
			"model_limits":         token.GetModelLimitsMap(),
			"model_limits_enabled": token.ModelLimitsEnabled,
			"expires_at":           expiredAt,
		},
	})
}

func AddToken(c *gin.Context) {
	request := tokenRequest{}
	err := c.ShouldBindJSON(&request)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token := request.Token
	user, err := model.GetUserCache(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if token.BypassRateLimit != nil && *token.BypassRateLimit && user.Role < common.RoleAdminUser {
		common.ApiErrorI18n(c, i18n.MsgAuthInsufficientPrivilege)
		return
	}
	key, ok := requestedCustomTokenKey(c, request.CustomKey, user.Role, false)
	if !ok {
		return
	}
	groups, err := getValidatedTokenGroups(user.Group, requestedTokenGroups(request.Groups, request.Group))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if len(token.Name) > 50 {
		common.ApiErrorI18n(c, i18n.MsgTokenNameTooLong)
		return
	}
	// 非无限额度时，检查额度值是否超出有效范围
	if !token.UnlimitedQuota {
		if token.RemainQuota < 0 {
			common.ApiErrorI18n(c, i18n.MsgTokenQuotaNegative)
			return
		}
		maxQuotaValue := int((1000000000 * common.QuotaPerUnit))
		if token.RemainQuota > maxQuotaValue {
			common.ApiErrorI18n(c, i18n.MsgTokenQuotaExceedMax, map[string]any{"Max": maxQuotaValue})
			return
		}
	}
	cleanToken := model.Token{
		UserId:             c.GetInt("id"),
		Name:               token.Name,
		Key:                key,
		CreatedTime:        common.GetTimestamp(),
		AccessedTime:       common.GetTimestamp(),
		ExpiredTime:        token.ExpiredTime,
		RemainQuota:        token.RemainQuota,
		UnlimitedQuota:     token.UnlimitedQuota,
		ModelLimitsEnabled: token.ModelLimitsEnabled,
		ModelLimits:        token.ModelLimits,
		AllowIps:           token.AllowIps,
		CrossGroupRetry:    token.CrossGroupRetry,
		BypassRateLimit:    common.GetPointer(token.ShouldBypassRateLimit(user.Role)),
	}
	if err := cleanToken.SetGroups(groups); err != nil {
		common.ApiError(c, err)
		return
	}
	maxTokens := operation_setting.GetMaxUserTokens()
	if key != "" {
		operation, err := cleanToken.OverwriteOwnedKey(maxTokens)
		if err != nil {
			tokenWriteAPIError(c, err)
			return
		}
		if operation != "" {
			c.JSON(http.StatusOK, gin.H{
				"success": true, "message": "", "operation": operation,
				"data": buildMaskedTokenResponse(&cleanToken, user.Role),
			})
			return
		}
	}
	count, err := model.CountUserTokens(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if int(count) >= maxTokens {
		tokenWriteAPIError(c, model.ErrTokenCountLimit)
		return
	}
	if key == "" {
		cleanToken.Key, err = common.GenerateKey()
		if err != nil {
			common.ApiErrorI18n(c, i18n.MsgTokenGenerateFailed)
			common.SysLog("failed to generate token key: " + err.Error())
			return
		}
	}
	operation := "created"
	err = cleanToken.Insert()
	if key != "" && errors.Is(err, model.ErrTokenKeyDuplicate) {
		// Another request may have inserted the same credential after the lookup.
		operation, err = cleanToken.OverwriteOwnedKey(maxTokens)
		if err == nil && operation == "" {
			err = model.ErrTokenKeyConflict
		}
	}
	if err != nil {
		tokenWriteAPIError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":   true,
		"message":   "",
		"operation": operation,
		"data":      buildMaskedTokenResponse(&cleanToken, user.Role),
	})
}

func DeleteToken(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	userId := c.GetInt("id")
	err := model.DeleteTokenById(id, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

func UpdateToken(c *gin.Context) {
	userId := c.GetInt("id")
	statusOnly := c.Query("status_only")
	request := tokenRequest{}
	err := c.ShouldBindJSON(&request)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token := request.Token
	if len(token.Name) > 50 {
		common.ApiErrorI18n(c, i18n.MsgTokenNameTooLong)
		return
	}
	if !token.UnlimitedQuota {
		if token.RemainQuota < 0 {
			common.ApiErrorI18n(c, i18n.MsgTokenQuotaNegative)
			return
		}
		maxQuotaValue := int((1000000000 * common.QuotaPerUnit))
		if token.RemainQuota > maxQuotaValue {
			common.ApiErrorI18n(c, i18n.MsgTokenQuotaExceedMax, map[string]any{"Max": maxQuotaValue})
			return
		}
	}
	cleanToken, err := model.GetTokenByIds(token.Id, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	user, err := model.GetUserCache(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if token.BypassRateLimit != nil && *token.BypassRateLimit && user.Role < common.RoleAdminUser {
		common.ApiErrorI18n(c, i18n.MsgAuthInsufficientPrivilege)
		return
	}
	groups := cleanToken.GetGroups()
	key, ok := requestedCustomTokenKey(c, request.CustomKey, user.Role, statusOnly != "")
	if !ok {
		return
	}
	updateGroups := false
	if request.Groups != nil {
		groups = requestedTokenGroups(request.Groups, nil)
		updateGroups = true
	} else if request.Group != nil {
		legacyGroups := requestedTokenGroups(nil, request.Group)
		legacyGroup := ""
		if len(legacyGroups) > 0 {
			legacyGroup = legacyGroups[0]
		}
		// Older clients submit the response's legacy primary group on every
		// update. Preserve an existing multi-group selection unless that
		// primary value was explicitly changed.
		if legacyGroup != cleanToken.Group {
			groups = legacyGroups
			updateGroups = true
		}
	}
	if statusOnly == "" && updateGroups {
		groups, err = getValidatedTokenGroups(user.Group, groups)
		if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if token.Status == common.TokenStatusEnabled {
		if cleanToken.Status == common.TokenStatusExpired && cleanToken.ExpiredTime <= common.GetTimestamp() && cleanToken.ExpiredTime != -1 {
			common.ApiErrorI18n(c, i18n.MsgTokenExpiredCannotEnable)
			return
		}
		if cleanToken.Status == common.TokenStatusExhausted && cleanToken.RemainQuota <= 0 && !cleanToken.UnlimitedQuota {
			common.ApiErrorI18n(c, i18n.MsgTokenExhaustedCannotEable)
			return
		}
	}
	if statusOnly != "" {
		cleanToken.Status = token.Status
	} else {
		// If you add more fields, please also update token.Update()
		cleanToken.Name = token.Name
		cleanToken.ExpiredTime = token.ExpiredTime
		cleanToken.RemainQuota = token.RemainQuota
		cleanToken.UnlimitedQuota = token.UnlimitedQuota
		cleanToken.ModelLimitsEnabled = token.ModelLimitsEnabled
		cleanToken.ModelLimits = token.ModelLimits
		cleanToken.AllowIps = token.AllowIps
		if updateGroups {
			if err := cleanToken.SetGroups(groups); err != nil {
				common.ApiError(c, err)
				return
			}
		}
		cleanToken.CrossGroupRetry = token.CrossGroupRetry
		if token.BypassRateLimit != nil {
			cleanToken.BypassRateLimit = token.BypassRateLimit
		}
	}
	if key != "" {
		err = cleanToken.UpdateWithKey(key)
	} else {
		err = cleanToken.Update()
	}
	if err != nil {
		tokenWriteAPIError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    buildMaskedTokenResponse(cleanToken, user.Role),
	})
}

type TokenBatch struct {
	Ids []int `json:"ids"`
}

func DeleteTokenBatch(c *gin.Context) {
	tokenBatch := TokenBatch{}
	if err := c.ShouldBindJSON(&tokenBatch); err != nil || len(tokenBatch.Ids) == 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	userId := c.GetInt("id")
	count, err := model.BatchDeleteTokens(tokenBatch.Ids, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    count,
	})
}

func GetTokenKeysBatch(c *gin.Context) {
	tokenBatch := TokenBatch{}
	if err := c.ShouldBindJSON(&tokenBatch); err != nil || len(tokenBatch.Ids) == 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if len(tokenBatch.Ids) > 100 {
		common.ApiErrorI18n(c, i18n.MsgBatchTooMany, map[string]any{"Max": 100})
		return
	}
	userId := c.GetInt("id")
	tokens, err := model.GetTokenKeysByIds(tokenBatch.Ids, userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	keysMap := make(map[int]string)
	for _, t := range tokens {
		keysMap[t.Id] = t.GetFullKey()
	}
	common.ApiSuccess(c, gin.H{"keys": keysMap})
}
