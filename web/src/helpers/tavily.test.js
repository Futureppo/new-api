import { describe, expect, test } from 'bun:test';
import { channelTestSupportsStream, getChannelTestEndpoints } from './channelTestEndpoints';
import { playgroundTemplate } from './playgroundEndpoints';
import { isManualModelFetchSupported } from '../constants/channel.constants';
import { pricingQuotaType, tavilyEndpoints, tavilyLabel } from './tavily';

describe('Tavily endpoint catalog', () => {
  test('supports discovery and streaming chat, with synchronous native tests', () => {
    expect(isManualModelFetchSupported(80)).toBe(true);
    expect(channelTestSupportsStream(80, '')).toBe(false);
    expect(channelTestSupportsStream(80, 'openai')).toBe(true);
  });

  for (const op of ['search', 'extract', 'map', 'crawl']) {
    test(op, () => {
      const model = 'tavily-' + op;
      const { path, method } = tavilyEndpoints[model];
      expect(method).toBe('POST');
      expect(path).toBe('/v1/' + op);
      const entry = getChannelTestEndpoints((key) => key).find(
        (item) => item.value === model,
      );
      expect(entry.label).toBe(`${tavilyLabel(model)} (${path})`);
      expect(entry.stream).toBe(false);
      const template = playgroundTemplate(model);
      expect(template.include_usage).toBe(true);
      expect(template.query || template.url || template.urls).toBeTruthy();
      const alias = { supported_endpoint_types: [model, 'openai'], quota_type: 1 };
      expect(pricingQuotaType(alias)).toBe('credit');
      expect(pricingQuotaType({ model_name: model })).toBe('credit');
      expect(pricingQuotaType({ model_name: 'gpt-search', quota_type: 1 })).toBe(1);
    });
  }
});
