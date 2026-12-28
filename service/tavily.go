package service

import (
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// Tavily uses the model price as a per-credit price. Round only after
// multiplying the complete amount, including a legitimate zero-credit usage.
func TavilyQuota(price types.PriceData, credits int) (int, error) {
	if !price.UsePrice {
		return 0, errors.New("configure a price per credit for this Tavily model")
	}
	amount := decimal.NewFromInt(int64(credits)).Mul(decimal.NewFromFloat(price.ModelPrice)).
		Mul(decimal.NewFromFloat(price.GroupRatioInfo.GroupRatio)).Mul(decimal.NewFromFloat(common.QuotaPerUnit)).Round(0).BigInt()
	if !amount.IsInt64() || int64(int(amount.Int64())) != amount.Int64() {
		return 0, errors.New("Tavily quota exceeds integer range")
	}
	return int(amount.Int64()), nil
}

func PostTavilyConsume(c *gin.Context, info *relaycommon.RelayInfo) {
	price := info.PriceData
	if err := SettleBilling(c, info, price.Quota); err != nil {
		logger.LogError(c, "error settling Tavily billing: "+err.Error())
	}
	model.UpdateUserUsedQuotaAndRequestCount(info.UserId, price.Quota)
	model.UpdateChannelUsedQuota(info.ChannelId, price.Quota)
	other := GenerateTextOtherInfo(c, info, 0, price.GroupRatioInfo.GroupRatio, 0, 0, 0, price.ModelPrice, price.GroupRatioInfo.GroupSpecialRatio)
	other["tavily_credits"] = info.TavilyCredits
	model.RecordConsumeLog(c, info.UserId, model.RecordConsumeLogParams{
		ChannelId: info.ChannelId, ModelName: info.GetDisplayModelName(),
		TokenName: c.GetString("token_name"), TokenId: info.TokenId, Quota: price.Quota,
		UseTimeSeconds: int(time.Since(info.StartTime).Seconds()), IsStream: info.IsStream,
		Group: info.UsingGroup, Other: other,
	})
}
