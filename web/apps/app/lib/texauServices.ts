/**
 * Packages that TexAu runs on its own account. On TexAu Cloud they always use TexAu credits, and a
 * workspace's own key for one of them is never used. Self-host uses the workspace's keys.
 * `richapi` is the package a key is saved under; `texau-v3-package` is the one its actions run under.
 */
export const TEXAU_SERVICE_PACKAGES: ReadonlySet<string> = new Set([
  'richapi',
  'texau-v3-package',
  'ai-ark',
  'openrouter',
  'openai',
  'anthropic',
  'gemini',
  'perplexity',
]);

/** Shown next to a saved connection that TexAu Cloud does not use. */
export const UNUSED_KEY_NOTE =
  'Not used on TexAu Cloud. These runs use TexAu credits.';

/** True when a run of this package is paid with TexAu credits, so no key is asked for. richApiRequired is false on TexAu Cloud. */
export function runsOnTexauCredits(
  packageKey: unknown,
  richApiRequired: boolean
): boolean {
  return (
    !richApiRequired &&
    typeof packageKey === 'string' &&
    TEXAU_SERVICE_PACKAGES.has(packageKey.toLowerCase())
  );
}

type ServiceAction = {
  displayName?: unknown;
  package?: { isTexauProvided?: unknown; packageKey?: unknown } | null;
};

/** The same for an action. "(Waterfall)" actions run on RichAPI, also when the package is not loaded. */
export function actionRunsOnTexauCredits(
  action: ServiceAction | null | undefined,
  richApiRequired: boolean
): boolean {
  if (richApiRequired || !action) {
    return false;
  }
  return action.package
    ? action.package.isTexauProvided === true ||
        runsOnTexauCredits(action.package.packageKey, richApiRequired)
    : /\(waterfall\)\s*$/i.test(String(action.displayName ?? ''));
}

// The catalog rows describe these services as run on "your own ... API key", which holds on self-host only.
const OWN_KEY_PHRASE =
  /\s*\(?\b(?:using|with|use) your own (?:AI ?Ark|RichAPI|OpenRouter|OpenAI|Anthropic|Gemini|Perplexity)(?: API)? key\b(?: \(no TexAu credits charged\))?\)?/gi;

/** A catalog description without the own-key claim on TexAu Cloud. Self-host gets it as is. */
export function catalogDescription<T extends string | null | undefined>(
  text: T,
  richApiRequired: boolean
): T | string {
  return text && !richApiRequired ? text.replace(OWN_KEY_PHRASE, '') : text;
}
