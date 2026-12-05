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

export const CUSTOM_TOKEN_KEY_ERROR =
  '密钥主体须为 1–128 位英文字母、数字、下划线或短横线，可带 sk- 前缀';

export const hasCustomTokenKey = (value) => Boolean(value?.trim());

export const isValidCustomTokenKey = (value) => {
  const input = value?.trim() || '';
  if (!input) return true;
  return /^[A-Za-z0-9_-]{1,128}$/.test(input.replace(/^sk-/, ''));
};

export const getTokenCreateCount = (values, root) =>
  root && hasCustomTokenKey(values.custom_key)
    ? 1
    : parseInt(values.tokenCount, 10) || 1;

export class StaleTokenKeyError extends Error {
  constructor() {
    super('Token key cache was invalidated');
  }
}

// Invalidating also detaches pending requests. Old responses may neither fill
// the cache nor provide a key to an awaiting copy/show action.
export const createTokenKeyCache = () => {
  let generation = 0;
  const values = new Map();
  const pending = new Map();
  const assertCurrent = (version) => {
    if (version !== generation) throw new StaleTokenKeyError();
  };
  return {
    version: () => generation,
    assertCurrent,
    clear: () => {
      generation++;
      values.clear();
      pending.clear();
    },
    get: (id, loader) => {
      if (values.has(id)) return Promise.resolve(values.get(id));
      if (pending.has(id)) return pending.get(id);
      const version = generation;
      const request = Promise.resolve()
        .then(loader)
        .then((key) => {
          assertCurrent(version);
          values.set(id, key);
          return key;
        })
        .finally(() => {
          if (pending.get(id) === request) pending.delete(id);
        });
      pending.set(id, request);
      return request;
    },
  };
};
