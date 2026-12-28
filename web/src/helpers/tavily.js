export const tavilyEndpoints = {
  'tavily-search': { path: '/v1/search', method: 'POST' },
  'tavily-extract': { path: '/v1/extract', method: 'POST' },
  'tavily-map': { path: '/v1/map', method: 'POST' },
  'tavily-crawl': { path: '/v1/crawl', method: 'POST' },
};

export const isTavilyModel = (model) => Object.hasOwn(tavilyEndpoints, model);

export const tavilyLabel = (endpoint) =>
  isTavilyModel(endpoint)
    ? 'Tavily ' + endpoint[7].toUpperCase() + endpoint.slice(8)
    : endpoint;

export const usesTavilyCredits = (record) =>
  isTavilyModel(record?.model_name) ||
  (Array.isArray(record?.supported_endpoint_types) &&
    record.supported_endpoint_types.some(isTavilyModel));

export const pricingQuotaType = (record) =>
  usesTavilyCredits(record) ? 'credit' : record.quota_type;
