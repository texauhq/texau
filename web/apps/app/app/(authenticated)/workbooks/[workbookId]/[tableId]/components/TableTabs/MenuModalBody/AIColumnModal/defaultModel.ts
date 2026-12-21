import type { AiModel } from '@/services/types';

const isGpt5 = (list: AiModel[]) =>
  list.find((m) => m.modelKey === 'openai/gpt-5-mini') ??
  list.find((m) => m.modelKey === 'gpt-5-mini') ??
  list.find((m) => m.name?.toLowerCase().includes('gpt-5-mini')) ??
  list.find((m) => m.name?.toLowerCase().includes('gpt-5'));

/**
 * Model a new AI column starts with. Hosted runs AI on TexAu's keys, so it
 * keeps GPT-5 Mini. Self-host needs a key: prefer models of a provider that
 * has one (server env key or workspace OpenRouter connection), else
 * OpenRouter (the key the docs ask for), else any model.
 * runnableProviders is null for hosted.
 */
export function pickDefaultModel(
  models: AiModel[],
  runnableProviders: Set<string> | null
): AiModel | undefined {
  if (!runnableProviders) return isGpt5(models);
  const connected = models.filter((m) => runnableProviders.has(m.provider));
  const openrouter = models.filter((m) => m.provider === 'openrouter');
  const pool = [connected, openrouter, models].find((p) => p.length > 0) ?? [];
  return (
    isGpt5(pool) ??
    pool.find((m) => m.name?.toLowerCase().includes('mini')) ??
    pool[0]
  );
}
