package constant

func TavilyEndpointForPath(path string) EndpointType {
	switch path {
	case "/v1/search":
		return EndpointTypeTavilySearch
	case "/v1/extract":
		return EndpointTypeTavilyExtract
	case "/v1/map":
		return EndpointTypeTavilyMap
	case "/v1/crawl":
		return EndpointTypeTavilyCrawl
	}
	return ""
}

func IsTavilyEndpoint(e EndpointType) bool {
	switch e {
	case EndpointTypeTavilySearch, EndpointTypeTavilyExtract, EndpointTypeTavilyMap, EndpointTypeTavilyCrawl:
		return true
	}
	return false
}
