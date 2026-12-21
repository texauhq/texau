import type { AiModel } from '@/services/types';
import { expect, test } from 'vitest';
import { pickDefaultModel } from './defaultModel';

const m = (id: string, name: string, provider: string, modelKey: string) =>
  ({ id, name, provider, modelKey }) as AiModel;
const models = [
  m('p1', 'GPT-5 Mini (via Perplexity)', 'perplexity', 'openai/gpt-5-mini'),
  m('o1', 'GPT-4o (via OpenRouter)', 'openrouter', 'openai/gpt-4o'),
  m('o2', 'GPT-4o Mini (via OpenRouter)', 'openrouter', 'openai/gpt-4o-mini'),
];

test('hosted keeps GPT-5 Mini', () => {
  expect(pickDefaultModel(models, null)?.id).toBe('p1');
});
test('oss with OpenRouter runnable picks OpenRouter', () => {
  expect(pickDefaultModel(models, new Set(['openrouter']))?.id).toBe('o2');
});
test('oss with no runnable provider picks OpenRouter', () => {
  expect(pickDefaultModel(models, new Set())?.id).toBe('o2');
});
test('oss with a Perplexity key (server env) picks Perplexity', () => {
  expect(pickDefaultModel(models, new Set(['perplexity']))?.id).toBe('p1');
});
