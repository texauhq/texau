import { expect, test } from 'vitest';
import type { CellData } from '@/services/types';
import { booleanOf, cellView, foundByLine, isEmailType, lowerEmail, primaryValue, providerLabels,
  cellForHosted,
  texauService,
  runErrorText,
} from './cells';

const ctx = {
  provider: 'Hunter',
  key: 'your Hunter key',
  model: 'claude-haiku-4.5',
} as const;

type ErrorCode =
  | 'rate_limited'
  | 'provider_down'
  | 'key_revoked'
  | 'key_missing'
  | 'token_limit'
  | 'out_of_balance'
  | 'interrupted';

function f(errorCode: ErrorCode): CellData {
  return {
    value: null,
    status: 'failed',
    userErrorMessage: null,
    validationError: null,
    waterfallSuccessfulProviderId: null,
    errorCode,
  };
}

test('cellView maps statuses and error codes', () => {
  expect(cellView(f('rate_limited'), ctx)).toEqual({
    state: 'failed',
    message:
      'Hunter rate limit hit on your Hunter key. Not charged. Retry in a minute.',
    fix: 'retry',
  });
  expect(cellView(f('provider_down'), ctx).message).toBe(
    'Hunter is down. Not charged. Retry later.'
  );
  expect(cellView(f('key_revoked'), ctx)).toMatchObject({
    message:
      'Hunter rejected your Hunter key. Not charged. Fix the key in Settings > Integrations.',
    fix: 'key',
  });
  expect(cellView(f('key_missing'), ctx)).toMatchObject({
    message: 'No Hunter key. Not charged. Add one in Settings > Integrations.',
    fix: 'key',
  });
  expect(cellView(f('token_limit'), ctx).message).toBe(
    'Prompt is over the claude-haiku-4.5 token limit. Not charged. Shorten the prompt.'
  );
  expect(cellView(f('out_of_balance'), ctx)).toMatchObject({
    message: 'Out of TexAu credits. Not charged.',
    fix: 'topup',
  });
  expect(cellView(f('out_of_balance'), { ...ctx, billing: false })).toEqual({
    state: 'failed',
    message: 'Run stopped. Not charged.',
  });
  expect(cellView(f('interrupted'), ctx)).toMatchObject({
    message: 'Run interrupted. Not charged.',
    fix: 'retry',
  });
  expect(cellView(undefined, ctx).state).toBe('empty');
  expect(cellView({ status: 'not_found' } as CellData, ctx).state).toBe(
    'no-match'
  );
  expect(cellView({ status: 'failed' } as CellData, ctx)).toMatchObject({
    state: 'failed',
    fix: 'retry',
  });
  expect(
    cellView(
      { status: 'failed', userErrorMessage: 'Provider timed out.' } as CellData,
      ctx
    )
  ).toMatchObject({
    state: 'failed',
    message: 'Provider timed out.',
    fix: 'retry',
  });
  expect(cellView({ status: 'processing' } as CellData, ctx).state).toBe(
    'running'
  );
  expect(cellView({ status: 'completed' } as CellData, ctx).state).toBe(
    'found'
  );
  expect(cellView({ status: 'condition_not_met' } as CellData, ctx).state).toBe(
    'skipped'
  );
  expect(
    cellView(
      {
        status: 'validation_failed',
        userErrorMessage: 'Not an email.',
      } as CellData,
      ctx
    )
  ).toMatchObject({ state: 'failed', message: 'Not an email.' });
  expect(cellView(f('provider_down'), ctx).fix).toBeUndefined();
  expect(cellView(f('token_limit'), ctx).fix).toBeUndefined();
  expect(
    cellView(
      {
        status: 'validation_failed',
        userErrorMessage: 'Not an email.',
      } as CellData,
      ctx
    ).fix
  ).toBeUndefined();
  expect(cellView({ status: 'skipped' } as CellData, ctx).state).toBe(
    'skipped'
  );
  expect(cellView({ status: 'queued' } as CellData, ctx).state).toBe('queued');
  expect(
    cellView({ status: 'queued', waitingOnColumnId: 'email' } as CellData, ctx)
  ).toMatchObject({ state: 'queued', message: 'Waiting on another column' });
  expect(
    cellView({ status: 'queued', waitingOnColumnId: 'col-1' } as CellData, {
      ...ctx,
      columnName: (id) => (id === 'col-1' ? 'Work email' : undefined),
    })
  ).toMatchObject({ state: 'queued', message: 'Waiting on Work email' });
  expect(cellView({ status: 'idle' } as CellData, ctx).state).toBe('empty');
  expect(
    cellView(
      {
        status: 'not_found',
        userErrorMessage: 'No match in 3 providers. 0 credits.',
      } as CellData,
      ctx
    ).message
  ).toBe('No match, 3 providers');
});

test('failed cell with RICHAPI_NOT_CONNECTED offers Connect RichAPI', () => {
  const failedCell = f('interrupted');
  const connect = {
    state: 'failed',
    message:
      'No RichAPI key. Not charged. Connect one in Settings > Integrations.',
    fix: 'richapi',
  };
  expect(
    cellView({ ...failedCell, errorCode: 'RICHAPI_NOT_CONNECTED' }, ctx)
  ).toEqual(connect);
  expect(
    cellView(
      {
        ...failedCell,
        errorCode: undefined,
        errorMessage:
          'RICHAPI_NOT_CONNECTED: workspace has no verified RichAPI key',
      },
      ctx
    )
  ).toEqual(connect);
  expect(
    cellView(
      {
        ...failedCell,
        errorCode: undefined,
        errorMessage: 'provider said RICHAPI_NOT_CONNECTED later',
        userErrorMessage: 'Provider timed out.',
      },
      ctx
    )
  ).toMatchObject({ message: 'Provider timed out.', fix: 'retry' });
});

test('providerLabels names the provider and the key the cell bills', () => {
  expect(providerLabels(undefined)).toEqual({
    provider: 'RichAPI',
    key: 'your RichAPI key',
  });
  expect(
    providerLabels({
      displayName: 'Find work email',
      package: { displayName: 'Hunter' },
    })
  ).toEqual({ provider: 'Hunter', key: 'your Hunter key' });
  expect(
    providerLabels({
      displayName: 'Find work email',
      package: { displayName: 'Prospeo', isTexauProvided: true },
    })
  ).toEqual({ provider: 'Prospeo', key: 'your RichAPI key' });
  expect(providerLabels({ displayName: 'Enrich company' })).toEqual({
    provider: 'Enrich company',
    key: 'your Enrich company key',
  });
});

test('providerLabels: self-hosted TexAu-provided AI Ark is the user\'s own key, RichAPI package is RichAPI', () => {
  const aiArk = { package: { displayName: 'AI Ark', packageKey: 'ai-ark', isTexauProvided: true } };
  expect(providerLabels(aiArk)).toEqual({ provider: 'AI Ark', key: 'your AI Ark key' });
  expect(providerLabels(aiArk, false)).toEqual({ provider: 'AI Ark', key: 'TexAu credits' });
  expect(
    providerLabels({ package: { displayName: 'Rich Api', packageKey: 'texau-v3-package', isTexauProvided: true } })
  ).toEqual({ provider: 'Rich Api', key: 'your RichAPI key' });
});

test('providerLabels shows TexAu credits on hosted, RichAPI by default', () => {
  expect(providerLabels({ package: { isTexauProvided: true } }, false)).toEqual({
    provider: 'TexAu',
    key: 'TexAu credits',
  });
  expect(
    providerLabels({ package: { displayName: 'TexAu Lead Search', isTexauProvided: true } }, false).provider
  ).toBe('TexAu Lead Search');
  expect(providerLabels({ package: { isTexauProvided: true } })).toEqual({
    provider: 'RichAPI',
    key: 'your RichAPI key',
  });
});

test('foundByLine names the provider that matched and its place in the waterfall', () => {
  const done = (id: string | null): CellData => ({
    value: 'a@b.test',
    status: 'completed',
    userErrorMessage: null,
    validationError: null,
    waterfallSuccessfulProviderId: id,
  });
  const hunter = { id: 'c1', action: { package: { displayName: 'Hunter' } } };
  const apollo = {
    id: 'c2',
    action: { id: 'a2', package: { displayName: 'Apollo' } },
  };
  expect(foundByLine(done('c2'), [hunter, apollo], true)).toBe(
    'Found by Apollo, provider 2 of 2. 1 TexAu credit.'
  );
  expect(foundByLine(done('a2'), [hunter, apollo], false)).toBe(
    'Found by Apollo, provider 2 of 2.'
  );
  expect(foundByLine(done(null), [hunter], true)).toBe(
    'Found by Hunter. 1 TexAu credit.'
  );
  expect(foundByLine(done('gone'), [hunter, apollo], true)).toBeUndefined();
  expect(
    foundByLine({ ...done(null), status: 'failed' }, [hunter], true)
  ).toBeUndefined();
});

test('foundByLine drops the provider clause when none is known and names RichAPI for TexAu packages', () => {
  const cell: CellData = {
    value: 'a@b.test',
    status: 'completed',
    userErrorMessage: null,
    validationError: null,
    waterfallSuccessfulProviderId: null,
  };
  expect(foundByLine(cell, [{ id: 'c1' }], true)).toBe('Found by RichAPI. 1 TexAu credit.');
  expect(foundByLine(cell, [{ id: 'c1' }], false)).toBe('Found by RichAPI.');
  const rich = { id: 'c1', action: { package: { isTexauProvided: true } } };
  expect(foundByLine(cell, [rich], false)).toBe('Found by RichAPI.');
  // hosted edition (richApiRequired false) never names RichAPI
  expect(foundByLine(cell, [rich], true, false)).toBe('Found by TexAu. 1 TexAu credit.');
});

test('primaryValue picks the answer and never the provider or log', () => {
  expect(primaryValue({ provider: 'crawl4ai', result: { email: 'a@b.com' } })).toBe('a@b.com');
  expect(primaryValue({ execution_log: [] })).toBeUndefined();
  expect(primaryValue({ data: { phone: 123 } })).toBe('123');
  expect(primaryValue([{ domain: 'x.com' }])).toBe('x.com');
  expect(primaryValue('  hi ')).toBe('hi');
});

test('booleanOf reads true and false only', () => {
  expect(booleanOf(true)).toBe(true);
  expect(booleanOf('false')).toBe(false);
  expect(booleanOf('yes')).toBeUndefined();
});

test('lowerEmail lowercases whole emails only', () => {
  expect(lowerEmail('Dharmesh@hubspot.com')).toBe('dharmesh@hubspot.com');
  expect(lowerEmail('Hello World')).toBe('Hello World');
  expect(isEmailType('workEmail')).toBe(true);
  expect(isEmailType('url')).toBe(false);
});

test('providerLabels on hosted falls back to TexAu credits for an unnamed action', () => {
  expect(providerLabels({}, false)).toEqual({ provider: 'TexAu', key: 'TexAu credits' });
  expect(providerLabels({}, true)).toEqual({ provider: 'RichAPI', key: 'your RichAPI key' });
});

test('lowerEmail preserves strings over 320 characters after trimming', () => {
  const boundary = `${'A'.repeat(316)}@B.C`;
  expect(lowerEmail(` ${boundary} `)).toBe(boundary.toLowerCase());
  expect(lowerEmail(` ${boundary}D `)).toBe(` ${boundary}D `);
});

test('lowerEmail requires a domain label before the first dot', () => {
  expect(lowerEmail('User@.Example.COM')).toBe('User@.Example.COM');
  expect(lowerEmail('User@Example.CO.UK')).toBe('user@example.co.uk');
});

const own = { provider: 'Rich Api', key: 'TexAu credits', billing: true };
const failed = (partial: Partial<CellData>): CellData => ({
  value: null,
  status: 'failed',
  userErrorMessage: null,
  validationError: null,
  waterfallSuccessfulProviderId: null,
  ...partial,
});
const OWN_KEY_CELLS = [
  { errorCode: 'RICHAPI_NOT_CONNECTED' },
  { errorMessage: 'RICHAPI_NOT_CONNECTED: connect it' },
  { errorMessage: 'richapi_insufficient_credits_byok: Your RichAPI key has no credits remaining.' },
  { userErrorMessage: 'Connect your RichAPI key in Integrations to run enrichments.' },
  {
    userErrorMessage:
      'Your RichAPI key has no credits remaining. Top up your RichAPI balance or update your RichAPI key in Integrations.',
  },
  {
    userErrorMessage:
      'Your RichAPI key has no credits to continue using the platform. Try removing your RichAPI key from Integrations to use platform credits instead.',
  },
  { userErrorMessage: 'RichAPI rejected your key. Update or reconnect it in Integrations.' },
  {
    userErrorMessage:
      'RichAPI denied this action for your connected key. Check your plan and permissions in RichAPI.',
  },
  { errorMessage: 'richapi_invalid_key: RichAPI rejected your key.' },
  { errorMessage: 'richapi_action_forbidden: RichAPI denied this action.' },
] as Partial<CellData>[];

test('hosted: an old cell that failed on an own key offers Run again', () => {
  for (const partial of [
    ...OWN_KEY_CELLS,
    { errorCode: 'key_missing' },
    { errorCode: 'key_revoked' },
  ] as Partial<CellData>[]) {
    const view = cellView(failed(partial), { ...own, richApiRequired: false, service: 'data' });
    expect(view).toEqual({
      state: 'failed',
      message: 'This run needed a provider key. Not charged. Run it again on TexAu credits.',
      fix: 'rerun',
    });
    expect(cellForHosted(failed(partial), own.key, false, 'data').userErrorMessage).toBe(view.message);
  }
});

// An action without a package gets the credits label, but TexAu does not run it.
test('hosted: a key error outside a TexAu service never offers a rerun on credits', () => {
  for (const errorCode of ['key_missing', 'key_revoked'] as const) {
    const cell = failed({ errorCode });
    const view = cellView(cell, { ...own, richApiRequired: false, service: null });
    expect(view.fix).toBe('key');
    expect(view.message).not.toMatch(/TexAu credits/);
    expect(cellForHosted(cell, own.key, false, null)).toBe(cell);
  }
});

test('runErrorText: a run error on hosted names no own key', () => {
  const rerun = 'This run needed a provider key. Not charged. Run it again on TexAu credits.';
  for (const [raw, shown] of [
    ['column failed: richapi_invalid_key: RichAPI rejected your key.', rerun],
    ['RICHAPI_NOT_CONNECTED: workspace has no verified RichAPI key', rerun],
    ['Your RichAPI key has no credits remaining. Top up.', rerun],
    ['API key for provider openrouter not found in account', AI_DOWN],
    ['API key for provider gemini is empty', AI_DOWN],
    ['Add your OpenAI key in Integrations to use AI columns.', AI_DOWN],
    ['AI API call failed: request failed with status 402', AI_DOWN],
    ['Provider timed out', 'Provider timed out'],
  ]) {
    expect(runErrorText(raw, false)).toBe(shown);
    expect(runErrorText(raw, true)).toBe(raw);
  }
});

test('hosted: a tool with its own key still asks to fix that key', () => {
  const ctx = { provider: 'Smartlead', key: 'your Smartlead key', richApiRequired: false };
  expect(cellView(failed({ errorCode: 'key_missing' }), ctx).fix).toBe('key');
  const cell = failed({ userErrorMessage: 'Provider timed out.' });
  expect(cellForHosted(cell, ctx.key, false)).toBe(cell);
});

test('hosted: a rate limit does not name a key', () => {
  expect(
    cellView(failed({ errorCode: 'rate_limited' }), { ...own, richApiRequired: false }).message
  ).toBe('Rich Api rate limit hit. Not charged. Retry in a minute.');
});

test('self-hosted: an own-key failure keeps its message and fix', () => {
  expect(cellView(failed(OWN_KEY_CELLS[0] as Partial<CellData>), { ...own, richApiRequired: true }).fix).toBe('richapi');
  for (const partial of OWN_KEY_CELLS) {
    const cell = failed(partial);
    expect(cellForHosted(cell, 'your RichAPI key', true)).toBe(cell);
  }
});

test('providerLabels: AI and RichAPI packages run on TexAu credits on hosted only', () => {
  for (const packageKey of ['openrouter', 'openai', 'richapi']) {
    const action = { package: { displayName: 'Some AI', packageKey, isTexauProvided: false } };
    expect(providerLabels(action, false).key).toBe('TexAu credits');
    expect(providerLabels(action, true).key).toBe('your Some AI key');
  }
  expect(providerLabels({ displayName: 'Phone Finder (Waterfall)' }, false).key).toBe('TexAu credits');
  expect(providerLabels({ package: { displayName: 'Smartlead', packageKey: 'SmartleadPackage' } }, false).key).toBe(
    'your Smartlead key'
  );
});

const AI_DOWN = 'AI is not available right now. Try again later or contact TexAu support.';
const SERVICE_DOWN = 'This service is not available right now. Try again later or contact TexAu support.';

test.each(['OpenRouter', 'OpenAI', 'Anthropic', 'Gemini', 'Perplexity'])(
  'hosted: a missing %s key on the TexAu side asks for no key and promises no rerun',
  (name) => {
    const cell = failed({ userErrorMessage: `Add your ${name} key in Integrations to use AI columns.` });
    const view = cellView(cell, { ...own, richApiRequired: false });
    expect(view).toEqual({ state: 'failed', message: AI_DOWN, fix: 'retry' });
    const shown = cellForHosted(cell, own.key, false);
    expect(shown.userErrorMessage).toBe(AI_DOWN);
    expect(cellView(shown, { ...own, richApiRequired: false })).toEqual(view);
    expect(cellForHosted(cell, own.key, true)).toBe(cell);
  }
);

// convertAPIError, convertAuthError and convertPermissionError in error_converter.go.
const CREDENTIAL_TEXTS = [
  'Authentication failed - Please verify your API credentials',
  'Authentication failed - Your credentials are invalid or expired. Please re-authenticate',
  'Authentication failed - Unable to obtain access token. Please re-authenticate in Settings',
  'Authentication error - Please verify your credentials in Settings',
  'Authentication required - Please connect your account to continue. Go to Settings to authenticate',
  'Authentication expired - Your session has expired. Please re-authenticate in Settings',
  'Invalid token response - The authentication provider returned an unexpected response. Please re-authenticate',
  'Missing credentials - Please add your API credentials in Settings',
  "Access denied - You don't have permission to access this resource. Please check your account permissions",
  'API request failed with status 402 - Please contact support if the issue persists',
];

test.each(CREDENTIAL_TEXTS)('hosted: a TexAu service does not send the user to their credentials: %s', (userErrorMessage) => {
  const cell = failed({ userErrorMessage });
  for (const [service, message] of [['ai', AI_DOWN], ['data', SERVICE_DOWN]] as const) {
    expect(cellView(cell, { ...own, richApiRequired: false, service })).toEqual({
      state: 'failed',
      message,
      fix: 'retry',
    });
    expect(cellForHosted(cell, own.key, false, service).userErrorMessage).toBe(message);
    expect(cellForHosted(cell, own.key, true, service)).toBe(cell);
  }
  // An HTTP column or a tool with its own account keeps the advice.
  expect(cellForHosted(cell, own.key, false)).toBe(cell);
});

test('texauService names the TexAu service behind a column on hosted', () => {
  const richapi = { id: 'r', action: { package: { packageKey: 'texau-v3-package', isTexauProvided: true } } };
  const hubspot = { id: 'h', action: { package: { packageKey: 'HubspotPackage', displayName: 'HubSpot' } } };
  const ai = { id: 'a', processorConfig: { prompt_id: 'p1' } };
  const http = { id: 'u', processorConfig: { http_endpoint: { url: 'https://example.com' } } };
  expect(texauService(richapi, [], false)).toBe('data');
  expect(texauService(ai, [], false)).toBe('ai');
  expect(texauService({ id: 'b', promptId: 'p1' }, [], false)).toBe('ai');
  expect(texauService(hubspot, [], false)).toBeNull();
  expect(texauService(http, [], false)).toBeNull();
  expect(texauService({ id: 'f', columnType: 'derived' }, [], false)).toBeNull();
  for (const column of [richapi, ai]) {
    expect(texauService(column, [], true)).toBeNull();
  }
  // A waterfall runs on credits only when every provider in it does.
  const waterfallGroup = { id: 'g' };
  const parent = { id: 'w', columnType: 'derived', waterfallGroup };
  const first = { ...richapi, columnType: 'processor', waterfallGroup };
  const second = { ...hubspot, columnType: 'processor', waterfallGroup };
  expect(texauService(parent, [parent, first], false)).toBe('data');
  expect(texauService(parent, [parent, first, second], false)).toBeNull();
});
