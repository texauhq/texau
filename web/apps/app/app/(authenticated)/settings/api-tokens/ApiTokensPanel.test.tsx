import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { store } from '@/store';
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { ApiTokensPanel } from './ApiTokensPanel';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

// The Radix checkbox measures itself. jsdom has no ResizeObserver.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver;

const SECRET = `txp_${'S3cr3tT0k3n'.repeat(4)}abcdefg`;

const api = vi.hoisted(() => ({
  isAuthReady: true,
  listOwn: vi.fn(),
  listWorkspace: vi.fn(),
  create: vi.fn(),
  revoke: vi.fn(),
}));
const members = vi.hoisted(() => ({ getMembers: vi.fn() }));
const workspace = vi.hoisted(() => ({
  current: {
    id: 'ws_1',
    name: 'Acme',
    orgId: 'org_1',
    memberId: 'm_1',
    role: 'EDITOR',
    isReadOnly: false,
  } as Record<string, unknown> | null,
}));

vi.mock('@/services/agentTokensApi', async (importOriginal) => {
  const actual =
    await importOriginal<typeof import('@/services/agentTokensApi')>();
  return { ...actual, useAgentTokensApi: () => api };
});

const mockEnv = vi.hoisted(() => ({
  NEXT_PUBLIC_API_URL: 'http://localhost:8080/api/v1',
  NEXT_PUBLIC_BILLING_API_URL: 'http://localhost:8080',
}));

vi.mock('@/env', () => ({
  env: mockEnv,
}));

vi.mock('@/services/membersApi', () => ({
  useMembersApi: () => members,
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({
    currentWorkspace: workspace.current,
    workspaces: [
      { id: 'ws_1', name: 'Acme' },
      { id: 'ws_2', name: 'Side project' },
    ],
    isInitialized: true,
  }),
}));

// Radix dialogs load a second React copy under vitest; a plain stub is enough here.
vi.mock('@repo/design-system/components/ui/dialog', () => {
  const Pass = ({ children }: { children?: ReactNode }) => (
    <div>{children}</div>
  );
  return {
    Dialog: ({ open, children }: { open: boolean; children?: ReactNode }) =>
      open ? <div role="dialog">{children}</div> : null,
    DialogContent: Pass,
    DialogHeader: Pass,
    DialogFooter: Pass,
    DialogTitle: ({ children }: { children?: ReactNode }) => (
      <h2>{children}</h2>
    ),
    DialogDescription: Pass,
  };
});

// Node's experimental localStorage shadows jsdom's; use plain maps. They keep
// key() and length so the test can scan every entry for the token.
function installStorage(name: 'localStorage' | 'sessionStorage') {
  const map = new Map<string, string>();
  const storage = {
    getItem: (key: string) => map.get(key) ?? null,
    setItem: (key: string, value: string) => {
      map.set(key, String(value));
    },
    removeItem: (key: string) => {
      map.delete(key);
    },
    clear: () => map.clear(),
    key: (index: number) => [...map.keys()][index] ?? null,
    get length() {
      return map.size;
    },
  };
  for (const target of [globalThis, window]) {
    Object.defineProperty(target, name, { configurable: true, value: storage });
  }
}

const DAY = 86_400_000;
const iso = (offsetDays: number) =>
  new Date(Date.now() + offsetDays * DAY).toISOString();

function token(overrides: Record<string, unknown> = {}) {
  return {
    id: 'tok_1',
    name: 'Claude Desktop',
    userId: 'user_me',
    workspaceId: 'ws_1',
    scopes: ['tables:read', 'rows:write'],
    tokenPrefix: 'txp_MznQByhR',
    status: 'active',
    createdAt: iso(-2),
    expiresAt: iso(28),
    lastUsedAt: null,
    lastUsedIp: null,
    revokedAt: null,
    ...overrides,
  };
}

beforeEach(() => {
  mockEnv.NEXT_PUBLIC_API_URL = 'http://localhost:8080/api/v1';
  delete process.env.NEXT_PUBLIC_DOCS_URL;
  api.isAuthReady = true;
  for (const fn of [api.listOwn, api.listWorkspace, api.create, api.revoke]) {
    fn.mockReset();
  }
  members.getMembers.mockReset();
  members.getMembers.mockResolvedValue({
    data: [
      { userId: 'user_me', user: { firstName: 'Me', lastName: 'Self' } },
      { userId: 'user_ana', user: { firstName: 'Ana', lastName: 'Lima' } },
    ],
    pagination: { total: 2, page: 1, limit: 100, totalPages: 1 },
  });
  api.listOwn.mockResolvedValue([]);
  api.listWorkspace.mockResolvedValue([]);
  workspace.current = {
    id: 'ws_1',
    name: 'Acme',
    orgId: 'org_1',
    memberId: 'm_1',
    role: 'EDITOR',
    isReadOnly: false,
  };
  installStorage('localStorage');
  installStorage('sessionStorage');
});

afterEach(() => {
  cleanup();
});

async function openCreate() {
  fireEvent.click(await screen.findByRole('button', { name: /Create token/ }));
  return screen.getByRole('dialog');
}

function storageText() {
  const dump = (s: Storage) =>
    Array.from({ length: s.length }, (_, i) => {
      const key = s.key(i) ?? '';
      return `${key}=${s.getItem(key)}`;
    }).join('\n');
  return `${dump(localStorage)}\n${dump(sessionStorage)}`;
}

describe('list', () => {
  test('shows the empty state in two sentences', async () => {
    render(<ApiTokensPanel />);
    expect(await screen.findByText('No tokens yet')).toBeTruthy();
    expect(
      screen.getByText(
        /lets a script or an AI agent, such as a local MCP bridge/
      )
    ).toBeTruthy();
  });

  test('shows a loading state, then the server error with a retry', async () => {
    let fail: (reason: unknown) => void = () => undefined;
    api.listOwn.mockReturnValueOnce(
      new Promise((_, reject) => {
        fail = reject;
      })
    );
    render(<ApiTokensPanel />);
    expect(screen.getByText('Loading tokens')).toBeTruthy();
    await act(async () => {
      fail({ message: 'database is down', status: 503 });
    });
    expect(screen.getByText('Could not load your tokens')).toBeTruthy();
    expect(screen.getByText('database is down')).toBeTruthy();
    api.listOwn.mockResolvedValueOnce([token()]);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('Claude Desktop')).toBeTruthy();
  });

  test('a network failure shows a plain fallback', async () => {
    api.listOwn.mockRejectedValueOnce({
      message: 'Failed to fetch',
      status: 0,
    });
    render(<ApiTokensPanel />);
    expect(await screen.findByText('The server did not answer.')).toBeTruthy();
  });

  test('renders each column and the active, soon, expired and revoked states', async () => {
    api.listOwn.mockResolvedValue([
      token({
        id: 'a',
        name: 'Used',
        lastUsedAt: iso(-1),
        lastUsedIp: '203.0.113.7',
      }),
      token({ id: 'b', name: 'Soon', expiresAt: iso(3) }),
      token({ id: 'c', name: 'Old', status: 'expired', expiresAt: iso(-1) }),
      token({ id: 'd', name: 'Gone', status: 'revoked', revokedAt: iso(-1) }),
    ]);
    render(<ApiTokensPanel />);
    const used = await screen.findByTestId('token-row-a');
    expect(within(used).getByText('txp_MznQByhR...')).toBeTruthy();
    expect(within(used).getByText('tables:read')).toBeTruthy();
    expect(within(used).getByText('rows:write')).toBeTruthy();
    expect(within(used).getByText('from 203.0.113.7')).toBeTruthy();
    expect(within(used).getByText('Active')).toBeTruthy();
    expect(
      within(used).getByRole('button', { name: 'Revoke Used' })
    ).toBeTruthy();

    const soon = screen.getByTestId('token-row-b');
    expect(within(soon).getAllByText('Expires soon')).toHaveLength(2);
    expect(within(soon).getByText('Never')).toBeTruthy();

    const old = screen.getByTestId('token-row-c');
    expect(within(old).getAllByText('Expired').length).toBeGreaterThan(0);
    expect(within(old).queryByRole('button', { name: /Revoke/ })).toBeNull();

    const gone = screen.getByTestId('token-row-d');
    expect(within(gone).getByText('Revoked')).toBeTruthy();
    expect(within(gone).queryByRole('button', { name: /Revoke/ })).toBeNull();
  });

  test('names the workspace when a token is in another workspace', async () => {
    api.listOwn.mockResolvedValue([
      token({ id: 'a' }),
      token({ id: 'b', name: 'Other', workspaceId: 'ws_2' }),
    ]);
    render(<ApiTokensPanel />);
    const row = await screen.findByTestId('token-row-b');
    expect(within(row).getByText('Side project')).toBeTruthy();
  });
});

describe('create', () => {
  test('validates on the client and sends nothing when invalid', async () => {
    render(<ApiTokensPanel />);
    const dialog = await openCreate();
    // The workspace is the selected one, read-only.
    const ws = within(dialog).getByLabelText('Workspace') as HTMLInputElement;
    expect(ws.value).toBe('Acme');
    expect(ws.readOnly).toBe(true);
    expect(
      (
        within(dialog).getByLabelText(
          'Expires after (days)'
        ) as HTMLInputElement
      ).value
    ).toBe('30');

    fireEvent.change(within(dialog).getByLabelText('Expires after (days)'), {
      target: { value: '91' },
    });
    fireEvent.click(
      within(dialog).getByRole('checkbox', { name: 'tables:read' })
    );
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create token' })
    );

    expect(within(dialog).getByText('Enter a name.')).toBeTruthy();
    expect(
      within(dialog).getByText('Choose at least one permission.')
    ).toBeTruthy();
    expect(
      within(dialog).getByText('Enter a whole number of days from 1 to 90.')
    ).toBeTruthy();
    expect(
      within(dialog).getByLabelText('Name').getAttribute('aria-invalid')
    ).toBe('true');

    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: 'x'.repeat(81) },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create token' })
    );
    expect(
      within(dialog).getByText('Use 80 characters or fewer.')
    ).toBeTruthy();
    expect(api.create).not.toHaveBeenCalled();
  });

  test.each([
    ['hosted', hostedFixture, /Runs use TexAu credits\./],
    ['self-hosted', ossFixture, /Runs call your provider keys\./],
  ])('%s: the run permission says what pays for a run', async (_name, fixture, line) => {
    render(
      <CapabilitiesProvider initial={fixture as never} source="backend">
        <ApiTokensPanel />
      </CapabilitiesProvider>
    );
    expect(within(await openCreate()).getByText(line)).toBeTruthy();
  });

  test('shows the token once, then drops it from the page, the store and storage', async () => {
    api.create.mockResolvedValue({
      ...token({
        id: 'new',
        name: 'Laptop bridge',
        scopes: ['tables:read', 'runs:execute'],
      }),
      token: SECRET,
    });
    render(<ApiTokensPanel />);
    const dialog = await openCreate();
    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: '  Laptop bridge  ' },
    });
    fireEvent.click(
      within(dialog).getByRole('checkbox', { name: 'runs:execute' })
    );
    fireEvent.change(within(dialog).getByLabelText('Expires after (days)'), {
      target: { value: '7' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create token' })
    );

    const field = (await screen.findByLabelText('Token')) as HTMLInputElement;
    expect(api.create).toHaveBeenCalledWith({
      name: 'Laptop bridge',
      workspaceId: 'ws_1',
      scopes: ['tables:read', 'runs:execute'],
      expiresInDays: 7,
    });
    expect(field.value).toBe(SECRET);
    expect(field.readOnly).toBe(true);
    expect(field.hasAttribute('data-sentry-mask')).toBe(true);
    expect(field.hasAttribute('data-ph-mask')).toBe(true);
    expect(field.className).toContain('ph-no-capture');
    expect(screen.getByText(/only time TexAu shows the token/)).toBeTruthy();

    // The new row is listed, without the secret.
    expect(screen.getByTestId('token-row-new')).toBeTruthy();
    expect(
      within(screen.getByTestId('token-row-new')).queryByText(SECRET)
    ).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'I have copied it' }));

    expect(screen.queryByLabelText('Token')).toBeNull();
    expect(document.body.innerHTML).not.toContain(SECRET);
    expect(JSON.stringify(store.getState())).not.toContain(SECRET);
    expect(storageText()).not.toContain(SECRET);
    expect(window.location.href).not.toContain(SECRET);
    expect(screen.getByText('Token created.')).toBeTruthy();
  });

  test('copy announces success', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    api.create.mockResolvedValue({ ...token({ id: 'n' }), token: SECRET });
    render(<ApiTokensPanel />);
    const dialog = await openCreate();
    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: 'CLI' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create token' })
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Copy token' }));
    expect(
      await screen.findByText('Token copied to the clipboard.')
    ).toBeTruthy();
    expect(writeText).toHaveBeenCalledWith(SECRET);
    // <output> is a status live region.
    const region = screen.getByText('Token copied to the clipboard.');
    expect(region.tagName).toBe('OUTPUT');
    expect(region.getAttribute('aria-live')).toBe('polite');
  });

  test('shows the server message inline when create fails', async () => {
    api.create.mockRejectedValue({
      message: 'You already have 20 live tokens.',
      status: 409,
      code: 'agent_token_limit',
    });
    render(<ApiTokensPanel />);
    const dialog = await openCreate();
    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: 'CLI' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create token' })
    );
    const alert = await within(dialog).findByRole('alert');
    expect(alert.textContent).toContain('The token was not created.');
    expect(alert.textContent).toContain('You already have 20 live tokens.');
    expect(screen.getByRole('dialog')).toBeTruthy();
  });

  test('a viewer can choose only tables:read and sees why', async () => {
    workspace.current = { ...workspace.current, role: 'VIEWER' };
    render(<ApiTokensPanel />);
    const dialog = await openCreate();
    const read = within(dialog).getByRole('checkbox', { name: 'tables:read' });
    expect(read.hasAttribute('disabled')).toBe(false);
    for (const scope of [
      'tables:write',
      'rows:write',
      'runs:execute',
      'tables:build',
    ]) {
      const box = within(dialog).getByRole('checkbox', { name: scope });
      expect(box.hasAttribute('disabled')).toBe(true);
      const line = document.getElementById(
        box.getAttribute('aria-describedby') ?? ''
      );
      expect(line?.textContent).toContain(
        'Needs the Editor role or higher. Your role in this workspace is Viewer.'
      );
    }
  });

  test('an editor can choose every scope', async () => {
    render(<ApiTokensPanel />);
    const dialog = await openCreate();
    for (const box of within(dialog).getAllByRole('checkbox')) {
      expect(box.hasAttribute('disabled')).toBe(false);
    }
  });

  test('a read-only workspace cannot create tokens', async () => {
    workspace.current = { ...workspace.current, isReadOnly: true };
    render(<ApiTokensPanel />);
    expect(await screen.findByText('This workspace is read-only')).toBeTruthy();
    expect(
      screen
        .getByRole('button', { name: /Create token/ })
        .hasAttribute('disabled')
    ).toBe(true);
  });
});

describe('revoke', () => {
  test('confirms by name, then the row shows revoked', async () => {
    api.listOwn.mockResolvedValue([token()]);
    api.revoke.mockResolvedValue(undefined);
    render(<ApiTokensPanel />);
    fireEvent.click(
      await screen.findByRole('button', { name: 'Revoke Claude Desktop' })
    );
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText('Revoke Claude Desktop?')).toBeTruthy();
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Revoke token' })
    );
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(api.revoke).toHaveBeenCalledWith('tok_1');
    const row = screen.getByTestId('token-row-tok_1');
    expect(within(row).getByText('Revoked')).toBeTruthy();
    expect(within(row).queryByRole('button', { name: /Revoke/ })).toBeNull();
    expect(screen.getByText('Token revoked.')).toBeTruthy();
  });

  test('shows the server message when revoke fails and keeps the row active', async () => {
    api.listOwn.mockResolvedValue([token()]);
    api.revoke.mockRejectedValue({
      message: 'token not found',
      status: 404,
      code: 'NOT_FOUND',
    });
    render(<ApiTokensPanel />);
    fireEvent.click(
      await screen.findByRole('button', { name: 'Revoke Claude Desktop' })
    );
    const dialog = screen.getByRole('dialog');
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Revoke token' })
    );
    const alert = await within(dialog).findByRole('alert');
    expect(alert.textContent).toContain('token not found');
    expect(
      within(screen.getByTestId('token-row-tok_1')).getByText('Active')
    ).toBeTruthy();
  });
});

describe('workspace tokens for admins', () => {
  test('an editor does not see or load the workspace list', async () => {
    render(<ApiTokensPanel />);
    await screen.findByText('No tokens yet');
    expect(screen.queryByText('All tokens in this workspace')).toBeNull();
    expect(api.listWorkspace).not.toHaveBeenCalled();
    expect(members.getMembers).not.toHaveBeenCalled();
  });

  test('an owner sees every token with the owner name and can revoke', async () => {
    workspace.current = { ...workspace.current, role: 'OWNER' };
    const mine = token({ id: 'mine', name: 'Mine' });
    const hers = token({ id: 'hers', name: 'Ana script', userId: 'user_ana' });
    const gone = token({ id: 'gone', name: 'Left', userId: 'user_left' });
    api.listOwn.mockResolvedValue([mine]);
    api.listWorkspace.mockResolvedValue([mine, hers, gone]);
    api.revoke.mockResolvedValue(undefined);
    render(<ApiTokensPanel />);

    const table = await screen.findByRole('table', {
      name: 'All tokens in this workspace',
    });
    expect(api.listWorkspace).toHaveBeenCalledWith('ws_1');
    await waitFor(() =>
      expect(within(table).getByText('Ana Lima')).toBeTruthy()
    );
    const rows = within(table).getAllByRole('row');
    expect(within(rows[1]).getByText('You')).toBeTruthy();
    expect(within(table).getByText('Former member')).toBeTruthy();

    fireEvent.click(
      within(table).getByRole('button', { name: 'Revoke Ana script' })
    );
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText(/belongs to Ana Lima/)).toBeTruthy();
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Revoke token' })
    );
    await waitFor(() => expect(api.revoke).toHaveBeenCalledWith('hers'));
    await waitFor(() =>
      expect(
        within(
          within(table).getByText('Ana script').closest('tr') as HTMLElement
        ).getByText('Revoked')
      ).toBeTruthy()
    );
  });

  test('shows the server message when the workspace list fails', async () => {
    workspace.current = { ...workspace.current, role: 'ADMIN' };
    api.listWorkspace.mockRejectedValue({
      message:
        'Only workspace admins and owners can list every token in a workspace.',
      status: 403,
    });
    render(<ApiTokensPanel />);
    expect(
      await screen.findByText(
        'Only workspace admins and owners can list every token in a workspace.'
      )
    ).toBeTruthy();
  });
});

describe('MCP setup guide', () => {
  const PLAIN_HTTP_WARNING =
    'texau-mcp refuses to send a token over plain http to a remote server. Put the API behind https first.';
  const SAME_ADDRESS_NOTE =
    'Use the same address in both steps. texau-mcp remembers the address you signed in to and refuses a different one.';

  test('toggles on the tokens page and switches between Claude Code and JSON config', async () => {
    const apiUrl = 'http://localhost:8080/api/v1';
    const expectedLogin = `TEXAU_API_URL=${apiUrl} texau-mcp login --token`;
    const expectedWindowsLogin = `$env:TEXAU_API_URL="${apiUrl}"; texau-mcp login --token`;
    const expectedClaude = `claude mcp add texau -e TEXAU_API_URL=${apiUrl} -- texau-mcp serve`;

    render(<ApiTokensPanel />);
    const toggle = await screen.findByRole('button', {
      name: 'How to connect an AI assistant',
    });
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(screen.queryByText(expectedLogin)).toBeNull();

    fireEvent.click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(screen.queryByText(PLAIN_HTTP_WARNING)).toBeNull();
    expect(screen.getByText(expectedLogin)).toBeTruthy();
    expect(screen.getByText('Windows (PowerShell)')).toBeTruthy();
    expect(screen.getByText(expectedWindowsLogin)).toBeTruthy();
    expect(
      screen.getByText('Paste the token when asked, then press Enter.')
    ).toBeTruthy();
    expect(screen.getByText(expectedClaude)).toBeTruthy();
    expect(screen.getByText(SAME_ADDRESS_NOTE)).toBeTruthy();
    expect(
      screen.getByText("Ask the assistant: 'Use the whoami tool.'")
    ).toBeTruthy();
    expect(screen.getByText('TEXAU_MCP_ENABLE_WRITES=true')).toBeTruthy();

    // Code blocks are keyboard reachable.
    const pres = document.querySelectorAll('pre');
    expect(pres.length).toBe(3);
    for (const pre of pres) {
      expect(pre.getAttribute('tabindex')).toBe('0');
    }

    fireEvent.click(screen.getByRole('tab', { name: 'JSON config' }));
    const configPre = document.querySelectorAll('pre')[2];
    expect(configPre).toBeTruthy();
    const parsed = JSON.parse(configPre.textContent ?? '');
    expect(parsed).toEqual({
      mcpServers: {
        texau: {
          command: 'texau-mcp',
          args: ['serve'],
          env: {
            TEXAU_API_URL: apiUrl,
          },
        },
      },
    });
    expect(screen.getByText(SAME_ADDRESS_NOTE)).toBeTruthy();

    fireEvent.click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(screen.queryByText(expectedLogin)).toBeNull();
  });

  test('renders in TokenRevealDialog without putting the token in any command or config', async () => {
    const apiUrl = 'http://localhost:8080/api/v1';
    const expectedLogin = `TEXAU_API_URL=${apiUrl} texau-mcp login --token`;
    const expectedWindowsLogin = `$env:TEXAU_API_URL="${apiUrl}"; texau-mcp login --token`;
    const expectedClaude = `claude mcp add texau -e TEXAU_API_URL=${apiUrl} -- texau-mcp serve`;

    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    api.create.mockResolvedValue({ ...token({ id: 'n' }), token: SECRET });

    render(<ApiTokensPanel />);
    const createDialog = await openCreate();
    fireEvent.change(within(createDialog).getByLabelText('Name'), {
      target: { value: 'MCP' },
    });
    fireEvent.click(
      within(createDialog).getByRole('button', { name: 'Create token' })
    );

    await screen.findByLabelText('Token');
    const revealDialog = screen.getByRole('dialog');
    const toggle = within(revealDialog).getByRole('button', {
      name: 'Use it with texau-mcp',
    });
    expect(toggle.getAttribute('aria-expanded')).toBe('false');

    fireEvent.click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');

    // Copy login command, Windows login command, and Claude Code command;
    // verify each copies the exact shown text and never contains the token.
    const shownClaudePres = revealDialog.querySelectorAll('pre');
    expect(shownClaudePres[0]?.textContent).toBe(expectedLogin);
    expect(shownClaudePres[1]?.textContent).toBe(expectedWindowsLogin);
    expect(shownClaudePres[2]?.textContent).toBe(expectedClaude);

    fireEvent.click(
      within(revealDialog).getByRole('button', { name: 'Copy login command' })
    );
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(expectedLogin)
    );

    fireEvent.click(
      within(revealDialog).getByRole('button', {
        name: 'Copy Windows (PowerShell) login command',
      })
    );
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(expectedWindowsLogin)
    );

    fireEvent.click(
      within(revealDialog).getByRole('button', {
        name: 'Copy Claude Code command',
      })
    );
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(expectedClaude)
    );

    for (const block of revealDialog.querySelectorAll('pre, code')) {
      expect(block.textContent).not.toContain(SECRET);
    }

    // Switch to JSON config tab and copy it; verify exact match and no token.
    fireEvent.click(
      within(revealDialog).getByRole('tab', { name: 'JSON config' })
    );
    for (const block of revealDialog.querySelectorAll('pre, code')) {
      expect(block.textContent).not.toContain(SECRET);
    }

    const expectedJson = JSON.stringify(
      {
        mcpServers: {
          texau: {
            command: 'texau-mcp',
            args: ['serve'],
            env: {
              TEXAU_API_URL: apiUrl,
            },
          },
        },
      },
      null,
      2
    );
    const jsonPre = revealDialog.querySelectorAll('pre')[2];
    expect(jsonPre?.textContent).toBe(expectedJson);

    fireEvent.click(
      within(revealDialog).getByRole('button', { name: 'Copy JSON config' })
    );
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(expectedJson));
    expect(writeText.mock.calls.flat().join('\n')).not.toContain(SECRET);
  });

  test('reads the API URL from runtime configuration and shows Full guide only when docs URL is configured', async () => {
    const apiUrl = 'https://api.acme.example/api/v1';
    mockEnv.NEXT_PUBLIC_API_URL = apiUrl;
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });

    render(<ApiTokensPanel />);

    fireEvent.click(
      await screen.findByRole('button', {
        name: 'How to connect an AI assistant',
      })
    );
    expect(screen.queryByText(PLAIN_HTTP_WARNING)).toBeNull();
    expect(screen.queryByRole('link', { name: 'Full guide' })).toBeNull();

    const expectedLogin = `TEXAU_API_URL=${apiUrl} texau-mcp login --token`;
    const expectedWindowsLogin = `$env:TEXAU_API_URL="${apiUrl}"; texau-mcp login --token`;
    const expectedClaude = `claude mcp add texau -e TEXAU_API_URL=${apiUrl} -- texau-mcp serve`;

    expect(screen.getByText(expectedLogin)).toBeTruthy();
    expect(screen.getByText(expectedWindowsLogin)).toBeTruthy();
    expect(screen.getByText(expectedClaude)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Copy login command' }));
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(expectedLogin)
    );

    fireEvent.click(
      screen.getByRole('button', { name: 'Copy Claude Code command' })
    );
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(expectedClaude)
    );

    fireEvent.click(screen.getByRole('tab', { name: 'JSON config' }));
    const configPre = document.querySelectorAll('pre')[2];
    expect(JSON.parse(configPre.textContent ?? '')).toEqual({
      mcpServers: {
        texau: {
          command: 'texau-mcp',
          args: ['serve'],
          env: {
            TEXAU_API_URL: apiUrl,
          },
        },
      },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Copy JSON config' }));
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(configPre.textContent)
    );

    cleanup();
    process.env.NEXT_PUBLIC_DOCS_URL = 'https://docs.acme.example';
    render(<ApiTokensPanel />);
    fireEvent.click(
      await screen.findByRole('button', {
        name: 'How to connect an AI assistant',
      })
    );
    const link = screen.getByRole('link', { name: 'Full guide' });
    expect(link.getAttribute('href')).toBe('https://docs.acme.example/');
  });

  test('warns instead of showing commands for a remote plain-http API URL', async () => {
    mockEnv.NEXT_PUBLIC_API_URL = 'http://api.acme.example/api/v1';
    render(<ApiTokensPanel />);

    fireEvent.click(
      await screen.findByRole('button', {
        name: 'How to connect an AI assistant',
      })
    );
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toBe(PLAIN_HTTP_WARNING);
    expect(document.querySelectorAll('pre').length).toBe(0);
  });

  test('allows loopback plain-http URLs and unparsable URLs without warning', async () => {
    for (const apiUrl of [
      'http://127.0.0.1:8080/api/v1',
      'http://[::1]:8080/api/v1',
      'not-a-valid-url',
    ]) {
      mockEnv.NEXT_PUBLIC_API_URL = apiUrl;
      render(<ApiTokensPanel />);
      fireEvent.click(
        await screen.findByRole('button', {
          name: 'How to connect an AI assistant',
        })
      );
      expect(screen.queryByText(PLAIN_HTTP_WARNING)).toBeNull();
      expect(
        screen.getByText(`TEXAU_API_URL=${apiUrl} texau-mcp login --token`)
      ).toBeTruthy();
      expect(
        screen.getByText(
          `$env:TEXAU_API_URL="${apiUrl}"; texau-mcp login --token`
        )
      ).toBeTruthy();
      expect(
        screen.getByText(
          `claude mcp add texau -e TEXAU_API_URL=${apiUrl} -- texau-mcp serve`
        )
      ).toBeTruthy();
      cleanup();
    }
  });
});
