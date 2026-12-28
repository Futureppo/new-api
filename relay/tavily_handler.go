package relay

import (
	"bytes"
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/relay/channel/tavily"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func TavilyHelper(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	info.InitChannelMeta(c)
	a := &tavily.Adaptor{}
	a.Init(info)
	invalid := func(err error) *types.NewAPIError {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if err := helper.ModelMappedHelper(c, info, nil); err != nil {
		return invalid(err)
	}
	if _, err := a.GetRequestURL(info); err != nil {
		return invalid(err)
	}
	var input any = info.Request
	if req, ok := info.Request.(*dto.GeneralOpenAIRequest); ok {
		var err error
		input, err = a.ConvertOpenAIRequest(c, info, req)
		if err != nil {
			return invalid(err)
		}
	}
	body, err := common.Marshal(input)
	if err != nil {
		return invalid(err)
	}
	if len(info.ParamOverride) > 0 {
		body, err = relaycommon.ApplyParamOverrideWithRelayInfo(body, info)
		if err != nil {
			if fixed, ok := relaycommon.AsParamOverrideReturnError(err); ok {
				return relaycommon.NewAPIErrorFromParamOverride(fixed)
			}
			return invalid(err)
		}
	}
	body, credits, err := tavily.Prepare(constant.EndpointType(info.UpstreamModelName), body)
	if err != nil {
		return invalid(err)
	}
	// Use the final parameters and the selected group's price on every retry.
	quota, err := service.TavilyQuota(info.PriceData, credits)
	if err != nil {
		return invalid(err)
	}
	info.PriceData.QuotaToPreConsume = max(0, quota)
	if info.Billing != nil {
		if err := info.Billing.Reserve(quota); err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeInsufficientUserQuota, http.StatusForbidden, types.ErrOptionWithSkipRetry())
		}
	} else if !info.PriceData.FreeModel || quota != 0 {
		if apiErr := service.PreConsumeBilling(c, quota, info); apiErr != nil {
			return apiErr
		}
	}
	resp, err := doChannelRPMGuardedRequest(c, info, func() (any, error) {
		return a.DoRequest(c, info, bytes.NewReader(body))
	})
	if err != nil {
		var apiErr *types.NewAPIError
		if errors.As(err, &apiErr) {
			return apiErr
		}
		return types.NewErrorWithStatusCode(err, types.ErrorCodeDoRequestFailed, http.StatusBadGateway)
	}
	httpResp, _ := resp.(*http.Response)
	if _, apiErr := a.DoResponse(c, httpResp, info); apiErr != nil {
		return apiErr
	}
	service.PostTavilyConsume(c, info)
	return nil
}
