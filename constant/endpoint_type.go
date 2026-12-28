package constant

type EndpointType string

const (
	EndpointTypeTavilySearch          EndpointType = "tavily-search"
	EndpointTypeTavilyExtract         EndpointType = "tavily-extract"
	EndpointTypeTavilyMap             EndpointType = "tavily-map"
	EndpointTypeTavilyCrawl           EndpointType = "tavily-crawl"
	EndpointTypeVertexNative          EndpointType = "vertex-native"
	EndpointTypeTypeSafeSystemOne     EndpointType = "typesafe-systemone"
	EndpointTypeOpenAI                EndpointType = "openai"
	EndpointTypeOpenAIResponse        EndpointType = "openai-response"
	EndpointTypeOpenAIResponseCompact EndpointType = "openai-response-compact"
	EndpointTypeOpenAIDecisions       EndpointType = "openai-decisions"
	EndpointTypeGeminiDecisions       EndpointType = "gemini-decisions"
	EndpointTypeAnthropic             EndpointType = "anthropic"
	EndpointTypeGemini                EndpointType = "gemini"
	EndpointTypeJinaRerank            EndpointType = "jina-rerank"
	EndpointTypeCohereChat            EndpointType = "cohere-chat"
	EndpointTypeCohereRerank          EndpointType = "cohere-rerank"
	EndpointTypeCohereEmbeddings      EndpointType = "cohere-embeddings"
	EndpointTypeImageGeneration       EndpointType = "image-generation"
	EndpointTypeEmbeddings            EndpointType = "embeddings"
	EndpointTypeModerations           EndpointType = "moderations"
	EndpointTypeOpenAIVideo           EndpointType = "openai-video"
	EndpointTypeBatchGeneration       EndpointType = "batch-generation"
	EndpointTypeAudioSpeech           EndpointType = "audio-speech"
	EndpointTypeAudioTranscription    EndpointType = "audio-transcription"
	//EndpointTypeMidjourney     EndpointType = "midjourney-proxy"
	//EndpointTypeSuno           EndpointType = "suno-proxy"
	//EndpointTypeKling          EndpointType = "kling"
	//EndpointTypeJimeng         EndpointType = "jimeng"
)
