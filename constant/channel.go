package constant

const (
	ChannelTypeUnknown        = 0
	ChannelTypeOpenAI         = 1
	ChannelTypeMidjourney     = 2
	ChannelTypeAzure          = 3
	ChannelTypeOllama         = 4
	ChannelTypeMidjourneyPlus = 5
	ChannelTypeOpenAIMax      = 6
	ChannelTypeOhMyGPT        = 7
	ChannelTypeCustom         = 8
	ChannelTypeAILS           = 9
	ChannelTypeAIProxy        = 10
	ChannelTypePaLM           = 11
	ChannelTypeAPI2GPT        = 12
	ChannelTypeAIGC2D         = 13
	ChannelTypeAnthropic      = 14
	ChannelTypeBaidu          = 15
	ChannelTypeZhipu          = 16
	ChannelTypeAli            = 17
	ChannelTypeXunfei         = 18
	ChannelType360            = 19
	ChannelTypeOpenRouter     = 20
	ChannelTypeAIProxyLibrary = 21
	ChannelTypeFastGPT        = 22
	ChannelTypeTencent        = 23
	ChannelTypeGemini         = 24
	ChannelTypeMoonshot       = 25
	ChannelTypeZhipu_v4       = 26
	ChannelTypePerplexity     = 27
	ChannelTypeLingYiWanWu    = 31
	ChannelTypeAws            = 33
	ChannelTypeCohere         = 34
	ChannelTypeMiniMax        = 35
	ChannelTypeSunoAPI        = 36
	ChannelTypeDify           = 37
	ChannelTypeJina           = 38
	ChannelCloudflare         = 39
	ChannelTypeSiliconFlow    = 40
	ChannelTypeVertexAi       = 41
	ChannelTypeMistral        = 42
	ChannelTypeDeepSeek       = 43
	ChannelTypeMokaAI         = 44
	ChannelTypeVolcEngine     = 45
	ChannelTypeBaiduV2        = 46
	ChannelTypeXinference     = 47
	ChannelTypeXai            = 48
	ChannelTypeCoze           = 49
	ChannelTypeKling          = 50
	ChannelTypeJimeng         = 51
	ChannelTypeVidu           = 52
	ChannelTypeSubmodel       = 53
	ChannelTypeDoubaoVideo    = 54
	ChannelTypeSora           = 55
	ChannelTypeReplicate      = 56
	ChannelTypeCodex          = 57
	ChannelTypeAgnesAI        = 58
	ChannelTypePoe            = 59
	ChannelTypeGCP            = 60
	ChannelTypeOpenAILocal    = 61
	ChannelTypeCerebras       = 62
	ChannelTypeOpenCode       = 63
	ChannelTypeOpenCodeGo     = 64
	ChannelTypeMistralConsole = 65
	ChannelTypeVercel         = 66
	ChannelTypeGMICloud       = 67
	ChannelTypeVyceAI         = 68
	ChannelTypeModal          = 69
	ChannelTypeKilo           = 70
	ChannelTypeTypeSafe       = 71
	ChannelTypeMiMo           = 72
	ChannelTypeCline          = 73
	ChannelTypeXunfeiMaas     = 74
	ChannelTypeVLLM           = 75
	ChannelTypeLiteLLM        = 76
	ChannelTypeQianwenAI      = 77
	ChannelTypeBilibili       = 78
	ChannelTypeBilibiliWeb    = 79
	ChannelTypeTavily         = 80
	ChannelTypeDummy          = ChannelTypeTavily + 1 // this one is only for count, do not add any channel after this

)

var ChannelBaseURLs = []string{
	"",                                    // 0
	"https://api.openai.com",              // 1
	"https://oa.api2d.net",                // 2
	"",                                    // 3
	"http://localhost:11434",              // 4
	"https://api.openai-sb.com",           // 5
	"https://api.openaimax.com",           // 6
	"https://api.ohmygpt.com",             // 7
	"",                                    // 8
	"https://api.caipacity.com",           // 9
	"https://api.aiproxy.io",              // 10
	"",                                    // 11
	"https://api.api2gpt.com",             // 12
	"https://api.aigc2d.com",              // 13
	"https://api.anthropic.com",           // 14
	"https://aip.baidubce.com",            // 15
	"https://open.bigmodel.cn",            // 16
	"https://dashscope.aliyuncs.com",      // 17
	"",                                    // 18
	"https://api.360.cn",                  // 19
	"https://openrouter.ai/api",           // 20
	"https://api.aiproxy.io",              // 21
	"https://fastgpt.run/api/openapi",     // 22
	"https://hunyuan.tencentcloudapi.com", //23
	"https://generativelanguage.googleapis.com", //24
	"https://api.moonshot.cn",                   //25
	"https://open.bigmodel.cn",                  //26
	"https://api.perplexity.ai",                 //27
	"",                                          //28
	"",                                          //29
	"",                                          //30
	"https://api.lingyiwanwu.com",               //31
	"",                                          //32
	"",                                          //33
	"https://api.cohere.ai",                     //34
	"https://api.minimax.chat",                  //35
	"",                                          //36
	"https://api.dify.ai",                       //37
	"https://api.jina.ai",                       //38
	"https://api.cloudflare.com",                //39
	"https://api.siliconflow.cn",                //40
	"",                                          //41
	"https://api.mistral.ai",                    //42
	"https://api.deepseek.com",                  //43
	"https://api.moka.ai",                       //44
	"https://ark.cn-beijing.volces.com",         //45
	"https://qianfan.baidubce.com",              //46
	"",                                          //47
	"https://api.x.ai",                          //48
	"https://api.coze.cn",                       //49
	"https://api.klingai.com",                   //50
	"https://visual.volcengineapi.com",          //51
	"https://api.vidu.cn",                       //52
	"https://llm.submodel.ai",                   //53
	"https://ark.cn-beijing.volces.com",         //54
	"https://api.openai.com",                    //55
	"https://api.replicate.com",                 //56
	"https://chatgpt.com",                       //57
	"https://apihub.agnes-ai.com",               //58
	"https://api.poe.com",                       //59
	"https://speech.googleapis.com",             //60
	"https://local.openai.com",                  //61
	"https://api.cerebras.ai",                   //62
	"https://opencode.ai/zen",                   //63
	"https://opencode.ai/zen/go",                //64
	"https://console.mistral.ai",                //65
	"https://ai-gateway.vercel.sh",              //66
	"https://api.gmi-serving.com",               //67
	"https://vyceai.com",                        //68
	"",                                          //69, Modal deployments use per-app base URLs
	"https://api.kilo.ai/api/gateway",           //70
	"https://api.typesafe.ai",                   //71
	"https://api.xiaomimimo.com",                //72
	"https://api.cline.bot/api",                 //73
	"https://maas-api.cn-huabei-1.xf-yun.com",   //74
	"",                                     //75, vLLM deployments use custom base URLs
	"",                                     //76, LiteLLM proxies use custom base URLs
	"https://maas.qianwenaiapi.com",        //77
	"https://index-translate.bilibili.com", //78
	"https://index-translate.bilibili.com", //79
	"https://api.tavily.com",               //80
}

var ChannelTypeNames = map[int]string{
	ChannelTypeUnknown:        "Unknown",
	ChannelTypeOpenAI:         "OpenAI",
	ChannelTypeMidjourney:     "Midjourney",
	ChannelTypeAzure:          "Azure",
	ChannelTypeOllama:         "Ollama",
	ChannelTypeMidjourneyPlus: "MidjourneyPlus",
	ChannelTypeOpenAIMax:      "OpenAIMax",
	ChannelTypeOhMyGPT:        "OhMyGPT",
	ChannelTypeCustom:         "Custom",
	ChannelTypeAILS:           "AILS",
	ChannelTypeAIProxy:        "AIProxy",
	ChannelTypePaLM:           "PaLM",
	ChannelTypeAPI2GPT:        "API2GPT",
	ChannelTypeAIGC2D:         "AIGC2D",
	ChannelTypeAnthropic:      "Anthropic",
	ChannelTypeBaidu:          "Baidu",
	ChannelTypeZhipu:          "Zhipu",
	ChannelTypeAli:            "Ali",
	ChannelTypeXunfei:         "Xunfei",
	ChannelType360:            "360",
	ChannelTypeOpenRouter:     "OpenRouter",
	ChannelTypeAIProxyLibrary: "AIProxyLibrary",
	ChannelTypeFastGPT:        "FastGPT",
	ChannelTypeTencent:        "Tencent",
	ChannelTypeGemini:         "Gemini",
	ChannelTypeMoonshot:       "Moonshot",
	ChannelTypeZhipu_v4:       "ZhipuV4",
	ChannelTypePerplexity:     "Perplexity",
	ChannelTypeLingYiWanWu:    "LingYiWanWu",
	ChannelTypeAws:            "AWS",
	ChannelTypeCohere:         "Cohere",
	ChannelTypeMiniMax:        "MiniMax",
	ChannelTypeSunoAPI:        "SunoAPI",
	ChannelTypeDify:           "Dify",
	ChannelTypeJina:           "Jina",
	ChannelCloudflare:         "Cloudflare",
	ChannelTypeSiliconFlow:    "SiliconFlow",
	ChannelTypeVertexAi:       "VertexAI",
	ChannelTypeMistral:        "Mistral",
	ChannelTypeDeepSeek:       "DeepSeek",
	ChannelTypeMokaAI:         "MokaAI",
	ChannelTypeVolcEngine:     "VolcEngine",
	ChannelTypeBaiduV2:        "BaiduV2",
	ChannelTypeXinference:     "Xinference",
	ChannelTypeXai:            "xAI",
	ChannelTypeCoze:           "Coze",
	ChannelTypeKling:          "Kling",
	ChannelTypeJimeng:         "Jimeng",
	ChannelTypeVidu:           "Vidu",
	ChannelTypeSubmodel:       "Submodel",
	ChannelTypeDoubaoVideo:    "DoubaoVideo",
	ChannelTypeSora:           "Sora",
	ChannelTypeReplicate:      "Replicate",
	ChannelTypeCodex:          "Codex",
	ChannelTypeAgnesAI:        "AgnesAI",
	ChannelTypePoe:            "Poe",
	ChannelTypeGCP:            "GCP",
	ChannelTypeOpenAILocal:    "OpenAI-local",
	ChannelTypeCerebras:       "Cerebras",
	ChannelTypeOpenCode:       "OpenCode Zen",
	ChannelTypeOpenCodeGo:     "OpenCode Go",
	ChannelTypeMistralConsole: "Mistral Console",
	ChannelTypeVercel:         "Vercel AI Gateway",
	ChannelTypeGMICloud:       "GMI Cloud",
	ChannelTypeVyceAI:         "VyceAI",
	ChannelTypeModal:          "Modal",
	ChannelTypeKilo:           "Kilo",
	ChannelTypeTypeSafe:       "TypeSafe",
	ChannelTypeMiMo:           "MiMo",
	ChannelTypeCline:          "Cline",
	ChannelTypeXunfeiMaas:     "Xunfei MaaS",
	ChannelTypeVLLM:           "vLLM",
	ChannelTypeLiteLLM:        "LiteLLM",
	ChannelTypeQianwenAI:      "QianwenAI",
	ChannelTypeBilibili:       "Bilibili",
	ChannelTypeBilibiliWeb:    "Bilibili Web",
	ChannelTypeTavily:         "Tavily",
}

func IsSelfHostedChannel(channelType int) bool {
	return channelType == ChannelTypeVLLM || channelType == ChannelTypeLiteLLM
}

// IsKeyOptionalChannel identifies channels that accept an empty upstream key.
// Mode-dependent anonymous authentication (such as Kilo) is handled separately.
func IsKeyOptionalChannel(channelType int) bool {
	return IsSelfHostedChannel(channelType) || channelType == ChannelTypeBilibili || channelType == ChannelTypeBilibiliWeb
}

func IsBilibiliWebEchoModel(name string) bool {
	return name == "index-echo-2b-s2st" || name == "index-echo-9b-s2st"
}

func GetChannelTypeName(channelType int) string {
	if name, ok := ChannelTypeNames[channelType]; ok {
		return name
	}
	return "Unknown"
}

type ChannelSpecialBase struct {
	ClaudeBaseURL string
	OpenAIBaseURL string
}

var ChannelSpecialBases = map[string]ChannelSpecialBase{
	"glm-coding-plan": {
		ClaudeBaseURL: "https://open.bigmodel.cn/api/anthropic",
		OpenAIBaseURL: "https://open.bigmodel.cn/api/coding/paas/v4",
	},
	"glm-coding-plan-international": {
		ClaudeBaseURL: "https://api.z.ai/api/anthropic",
		OpenAIBaseURL: "https://api.z.ai/api/coding/paas/v4",
	},
	"kimi-coding-plan": {
		ClaudeBaseURL: "https://api.kimi.com/coding",
		OpenAIBaseURL: "https://api.kimi.com/coding/v1",
	},
	"doubao-coding-plan": {
		ClaudeBaseURL: "https://ark.cn-beijing.volces.com/api/coding",
		OpenAIBaseURL: "https://ark.cn-beijing.volces.com/api/coding/v3",
	},
}
