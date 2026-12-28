package types

type RelayFormat string

const (
	RelayFormatTavily                    RelayFormat = "tavily"
	RelayFormatTypeSafe                  RelayFormat = "typesafe"
	RelayFormatOpenAI                    RelayFormat = "openai"
	RelayFormatClaude                                = "claude"
	RelayFormatGemini                                = "gemini"
	RelayFormatOpenAIResponses                       = "openai_responses"
	RelayFormatOpenAIResponsesCompaction             = "openai_responses_compaction"
	RelayFormatOpenAIDecisions                       = "openai_decisions"
	RelayFormatGeminiDecisions                       = "gemini_decisions"
	RelayFormatOpenAIAudio                           = "openai_audio"
	RelayFormatOpenAIImage                           = "openai_image"
	RelayFormatOpenAIRealtime                        = "openai_realtime"
	RelayFormatOpenAILocalSearch                     = "openai_local_search"
	RelayFormatRerank                                = "rerank"
	RelayFormatEmbedding                             = "embedding"
	RelayFormatMistralNative                         = "mistral_native"
	RelayFormatMistralRealtime                       = "mistral_realtime"

	RelayFormatTask    = "task"
	RelayFormatMjProxy = "mj_proxy"
)
