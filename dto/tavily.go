package dto

import (
	"encoding/json"
	"strings"

	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

// Preserve provider extensions and explicit zero values through channel overrides.
type TavilyRequest map[string]json.RawMessage

func (r TavilyRequest) GetTokenCountMeta() *types.TokenCountMeta {
	return &types.TokenCountMeta{TokenType: types.TokenTypeTokenizer, CombineText: strings.Join([]string{
		string(r["query"]), string(r["url"]), string(r["urls"]), string(r["instructions"]),
	}, "\n")}
}

func (r TavilyRequest) IsStream(*gin.Context) bool { return false }
func (r TavilyRequest) SetModelName(string)        {}
