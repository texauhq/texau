const BASE_DELAY_MS = 1000;
const MAX_DELAY_MS = 30_000;

/**
 * Delay before reconnect attempt number `attempt` (0 for the first retry after a
 * drop): exponential from 1 s, capped at 30 s, with half of it randomised so
 * many clients do not retry in step.
 */
export function reconnectDelayMs(
  attempt: number,
  random: number = Math.random()
): number {
  const ceiling = Math.min(MAX_DELAY_MS, BASE_DELAY_MS * 2 ** attempt);
  return Math.round(ceiling / 2 + (random * ceiling) / 2);
}
