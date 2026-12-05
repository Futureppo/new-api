/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

import { describe, expect, test } from 'bun:test';
import {
  createTokenKeyCache,
  getTokenCreateCount,
  isValidCustomTokenKey,
  StaleTokenKeyError,
} from './tokenCustomization';

describe('custom token keys', () => {
  test('accepts optional prefix and exact length boundaries', () => {
    for (const value of [
      '',
      null,
      ' ',
      'a',
      '_',
      'sk-my-service_KEY-12',
      ' sk-a ',
      'z'.repeat(128),
      'sk-' + 'z'.repeat(128),
    ]) {
      expect(isValidCustomTokenKey(value)).toBe(true);
    }
    for (const value of [
      'sk-',
      'z'.repeat(129),
      'bad key',
      'bad\nkey',
      '密钥',
      'key/path',
      'key.secret',
    ]) {
      expect(isValidCustomTokenKey(value)).toBe(false);
    }
  });

  test('custom input creates one token even if the count is stale', () => {
    expect(
      getTokenCreateCount(
        { custom_key: 'sk-service-key', tokenCount: 5 },
        true,
      ),
    ).toBe(1);
    expect(getTokenCreateCount({ custom_key: ' ', tokenCount: 5 }, true)).toBe(
      5,
    );
    expect(
      getTokenCreateCount({ custom_key: 'forged', tokenCount: 5 }, false),
    ).toBe(5);
  });
});

describe('token key cache after editing', () => {
  test('reuses current requests but rejects delayed old responses', async () => {
    const cache = createTokenKeyCache();
    let resolveOld;
    const loader = () =>
      new Promise((resolve) => {
        resolveOld = resolve;
      });
    const old = cache.get(1, loader);
    expect(cache.get(1, loader) === old).toBe(true);
    await Promise.resolve();
    cache.clear();
    const rejected = old.catch((error) => error);
    const fresh = cache.get(1, async () => 'new-key');
    resolveOld('old-key');
    expect(await rejected).toBeInstanceOf(StaleTokenKeyError);
    expect(await fresh).toBe('new-key');
    expect(
      await cache.get(1, () => {
        throw new Error('unexpected fetch');
      }),
    ).toBe('new-key');
  });

  test('a previously revealed key is fetched again after invalidation', async () => {
    const cache = createTokenKeyCache();
    expect(await cache.get(2, async () => 'old-key')).toBe('old-key');
    const version = cache.version();
    cache.clear();
    expect(() => cache.assertCurrent(version)).toThrow(StaleTokenKeyError);
    expect(await cache.get(2, async () => 'replacement-key')).toBe(
      'replacement-key',
    );
  });

  test('failed requests can be retried', async () => {
    const cache = createTokenKeyCache();
    await expect(
      cache.get(3, async () => {
        throw new Error('network');
      }),
    ).rejects.toThrow('network');
    expect(await cache.get(3, async () => 'retry-key')).toBe('retry-key');
  });
});
