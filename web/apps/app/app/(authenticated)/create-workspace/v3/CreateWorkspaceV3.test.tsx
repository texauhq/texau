import { configureStore } from '@reduxjs/toolkit';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import { V3Provider } from '@/providers/V3Provider';
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react';
import { Provider } from 'react-redux';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
  initializeWorkspace,
  workspaceSlice,
} from '@/store/slices/workspaceSlice';
import { setUserData, userSlice } from '@/store/slices/userSlice';
import type { User } from '@/store/types';
import CreateWorkspacePage from '../page';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const TRIAL_SENTENCE = 'Starts with a 14-day trial. No card needed.';
const LATER_SENTENCE =
  'No credits included. Choose a plan to run enrichments here.';

vi.hoisted(() => {
  process.env.NEXT_PUBLIC_APP_URL = 'http://localhost:3000';
  process.env.NEXT_PUBLIC_WEB_URL = 'http://localhost:3000';
  process.env.NEXT_PUBLIC_API_URL = 'http://api.test';
  process.env.NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY = 'pk_test';
  process.env.NEXT_PUBLIC_CLERK_SIGN_IN_URL = '/sign-in';
  process.env.NEXT_PUBLIC_CLERK_SIGN_UP_URL = '/sign-up';
  process.env.NEXT_PUBLIC_CLERK_AFTER_SIGN_IN_URL = '/workbooks';
  process.env.NEXT_PUBLIC_CLERK_AFTER_SIGN_UP_URL = '/workbooks';
  process.env.NEXT_PUBLIC_PRIVACY_PATH = '/privacy';
  process.env.NEXT_PUBLIC_TERMS_PATH = '/terms';
  process.env.NEXT_PUBLIC_HELP_PATH = '/help';
  process.env.NEXT_PUBLIC_DEFAULT_TEMPLATE_PREVIEW_IMAGE =
    'http://localhost:3000/preview.png';
  process.env.NEXT_PUBLIC_DEFAULT_TEMPLATE_VIDEO_URL =
    'http://localhost:3000/preview.mp4';
});

const routerState = vi.hoisted(() => ({
  push: vi.fn(),
  replace: vi.fn(),
}));

const searchState = vi.hoisted(() => ({ value: '' }));

vi.mock('next/navigation', () => ({
  useRouter: () => routerState,
  usePathname: () => '/create-workspace',
  useSearchParams: () => new URLSearchParams(searchState.value),
}));

vi.mock('@repo/auth/client', () => ({
  useAuth: () => ({
    getToken: async () => 'token',
    isLoaded: true,
    isSignedIn: true,
  }),
  useUser: () => ({
    user: { firstName: 'Ada' },
  }),
}));

const api = vi.hoisted(() => ({
  isAuthReady: true,
  checkWorkspaceSlug: vi.fn(),
  createWorkspace: vi.fn(),
  updateWorkspace: vi.fn(),
}));

const keys = vi.hoisted(() => ({
  testProviderKey: vi.fn(),
  getProviders: vi.fn(),
  addApiKey: vi.fn(),
}));

const toast = vi.hoisted(() => vi.fn());

vi.mock('@repo/design-system/components/ui/sonner', () => ({ toast }));

const workspaceStorage = vi.hoisted(() => ({ setWorkspaceInStorage: vi.fn() }));

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => api,
}));

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => keys,
}));

vi.mock('@/utils/workspace', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/utils/workspace')>()),
  ...workspaceStorage,
}));


const workspaceRecord = {
  id: 'w1',
  name: 'Workspace',
  orgId: 'org-1',
  memberId: 'm1',
  role: 'owner',
};

type Ws = Omit<typeof workspaceRecord, 'id'> & { id: string; slug?: string };

function makeStore(workspaces: Ws[] = [workspaceRecord]) {
  const store = configureStore({
    reducer: {
      workspace: workspaceSlice.reducer,
      user: userSlice.reducer,
    },
  });
  store.dispatch(
    setUserData({ id: 'u1', Workspace: workspaces } as unknown as User)
  );
  store.dispatch(initializeWorkspace(workspaces[0]?.id ?? null));
  return store;
}

// What GET /users/me answers after the page has loaded.
let reloaded: Ws[] | 'down' = [];

const fetchMock = vi.fn(
  async (input: RequestInfo | URL, _init?: RequestInit) => {
    const url = String(input);

    const json = async () => {
      if (url.endsWith('/users/me')) {
        if (reloaded === 'down') {
          throw new Error('down');
        }
        return {
          message: 'ok',
          data: {
            id: 'u1',
            email: 'ada@example.com',
            firstName: 'Ada',
            lastName: 'Lovelace',
            Workspace: reloaded,
            organization: [],
            availableWorkspaces: [],
          },
        };
      }
      return {
        message: 'ok',
        data: {
          id: 'new-ws',
          name: 'North',
          organisationId: 'org-1',
          createdAt: '',
          updatedAt: '',
        },
      };
    };
    return {
      ok: true,
      status: 200,
      statusText: 'OK',
      json,
    };
  }
);

function renderPage(
  flag: boolean,
  richApiRequired?: boolean,
  workspaces?: Ws[]
) {
  const page = (
    <V3Provider initial={flag}>
      <CreateWorkspacePage />
    </V3Provider>
  );
  return render(
    <Provider store={makeStore(workspaces)}>
      {richApiRequired === undefined ? (
        page
      ) : (
        <CapabilitiesProvider
          initial={
            {
              ...ossFixture,
              richApiRequired,
              billingEnabled: !richApiRequired,
            } as never
          }
          source="backend"
        >
          {page}
        </CapabilitiesProvider>
      )}
    </Provider>
  );
}

beforeEach(() => {
  routerState.push.mockReset();
  routerState.replace.mockReset();
  reloaded = [workspaceRecord];
  searchState.value = '';
  fetchMock.mockClear();
  api.checkWorkspaceSlug.mockReset();
  api.checkWorkspaceSlug.mockImplementation(async (slug: string) =>
    slug === 'taken'
      ? { available: false, reason: 'taken' }
      : { available: true }
  );
  api.updateWorkspace.mockReset();
  api.updateWorkspace.mockResolvedValue(undefined);
  api.createWorkspace.mockReset();
  api.createWorkspace.mockResolvedValue({
    message: 'ok',
    data: {
      id: 'new-ws',
      name: 'North',
      organisationId: 'org-1',
      createdAt: '',
      updatedAt: '',
    },
  });
  keys.testProviderKey.mockReset();
  keys.getProviders.mockReset();
  keys.getProviders.mockResolvedValue({
    data: [{ id: 'pkg_rich', packageKey: 'richapi' }],
  });
  keys.addApiKey.mockReset();
  keys.addApiKey.mockResolvedValue({ message: 'ok', data: {} });
  toast.mockReset();
  workspaceStorage.setWorkspaceInStorage.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  cleanup();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

const TAKEN_HINT = /taken is taken\. Try/;
const RESERVED_HINT = /settings is reserved by TexAu/;


test('a true flag checks the slug, creates without a plan, then tests and saves the key', async () => {
  renderPage(true, true);
  const create = () =>
    screen.getByRole('button', {
      name: 'Create workspace',
    }) as HTMLButtonElement;
  expect(api.checkWorkspaceSlug).not.toHaveBeenCalled();

  fireEvent.click(create());
  expect(
    screen.getByText('Name the workspace. Your team sees this name.')
  ).toBeTruthy();
  expect(api.createWorkspace).not.toHaveBeenCalled();

  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'taken' },
  });
  expect(
    (screen.getByLabelText('Workspace URL') as HTMLInputElement).value
  ).toBe('taken');
  expect(await screen.findByText(TAKEN_HINT)).toBeTruthy();
  expect(create().disabled).toBe(true);

  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'North' },
  });
  expect(
    (screen.getByLabelText('Workspace URL') as HTMLInputElement).value
  ).toBe('north');
  expect(await screen.findByText('north is free.')).toBeTruthy();
  expect(api.checkWorkspaceSlug).toHaveBeenLastCalledWith('north');
  fireEvent.click(create());

  expect(await screen.findByLabelText('RichAPI key')).toBeTruthy();
  expect(api.createWorkspace).toHaveBeenCalledWith({
    name: 'North',
    organisationId: 'org-1',
    baseUrl: window.location.origin,
    slug: 'north',
  });
  expect(workspaceStorage.setWorkspaceInStorage).toHaveBeenCalledWith('new-ws');
  expect(screen.getByText('North is ready')).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Continue without a key' }).getAttribute('href')
  ).toBe('/onboarding?keys=skipped');

  fireEvent.change(screen.getByLabelText('RichAPI key'), { target: { value: '   ' } });
  expect(screen.queryByRole('button', { name: 'Save and continue' })).toBeNull();
  expect(screen.getByRole('link', { name: 'Continue without a key' })).toBeTruthy();

  keys.testProviderKey.mockResolvedValueOnce({
    ok: true,
    balance: 0,
    charged: false,
  });
  fireEvent.change(screen.getByLabelText('RichAPI key'), {
    target: { value: 'zero' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Test key' }));
  expect(
    await screen.findByText('Key works, but its RichAPI balance is 0')
  ).toBeTruthy();
  expect(keys.testProviderKey).toHaveBeenCalledWith({
    provider: 'richapi',
    key: 'zero',
  });

  keys.testProviderKey.mockResolvedValueOnce({
    ok: false,
    balance: null,
    charged: false,
  });
  fireEvent.change(screen.getByLabelText('RichAPI key'), {
    target: { value: 'bad' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Test key' }));
  expect(
    await screen.findByText('RichAPI did not accept this key')
  ).toBeTruthy();

  keys.testProviderKey.mockRejectedValueOnce(new Error('down'));
  fireEvent.click(screen.getByRole('button', { name: 'Test again' }));
  expect(await screen.findByText('Could not test this key')).toBeTruthy();

  // Save tests an untested key first, then stores it.
  keys.testProviderKey.mockResolvedValueOnce({
    ok: true,
    balance: 120,
    charged: false,
  });
  fireEvent.change(screen.getByLabelText('RichAPI key'), {
    target: { value: 'rk_live' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Save and continue' }));
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/onboarding?keys=saved')
  );
  expect(keys.addApiKey).toHaveBeenCalledWith({
    packageId: 'pkg_rich',
    credentials: { api_key: 'rk_live' },
    keyName: 'RichAPI key',
  });
  expect(toast).toHaveBeenCalledWith('RichAPI key saved');
  expect(document.body.textContent).not.toContain('1,000');
});

test('a failed key save keeps the key and says so', async () => {
  keys.addApiKey.mockRejectedValueOnce(new Error('down'));
  searchState.value = 'existing=1&name=North';
  renderPage(true, true);
  expect(
    (screen.getByLabelText('Workspace name') as HTMLInputElement).value
  ).toBe('North');
  expect(await screen.findByText('north is free.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  expect(await screen.findByLabelText('RichAPI key')).toBeTruthy();
  expect(screen.getByText('Step 2 of 3 · Keys')).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Continue without a key' }).getAttribute('href')
  ).toBe('/onboarding?existing=1&keys=skipped');

  keys.testProviderKey.mockResolvedValueOnce({
    ok: true,
    balance: 5,
    charged: false,
  });
  fireEvent.change(screen.getByLabelText('RichAPI key'), {
    target: { value: 'rk_live' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Test key' }));
  expect(await screen.findByText('Key works')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Save and continue' }));
  expect(await screen.findByText('The key did not save')).toBeTruthy();
  expect(keys.testProviderKey).toHaveBeenCalledTimes(1);
  expect(routerState.push).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Save and continue' }));
  await waitFor(() => expect(routerState.push).toHaveBeenCalledWith('/onboarding?existing=1&keys=saved'));
});

test('a failed create stays on the name step with an error', async () => {
  api.createWorkspace.mockRejectedValueOnce(new Error('down'));
  renderPage(true);
  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'North' },
  });
  expect(await screen.findByText('north is free.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  expect(await screen.findByText('The workspace was not created')).toBeTruthy();
  expect(
    screen.getByText(
      'Try again in a few minutes or contact support. Your name and URL are still here.'
    )
  ).toBeTruthy();
  expect(
    (screen.getByLabelText('Workspace name') as HTMLInputElement).value
  ).toBe('North');
  expect(screen.queryByLabelText('RichAPI key')).toBeNull();
});

test('a name with no URL letters still creates the workspace', async () => {
  renderPage(true);
  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: '日本語' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  await vi.waitFor(() => expect(api.createWorkspace).toHaveBeenCalled());
  expect(api.checkWorkspaceSlug).not.toHaveBeenCalled();
});

test('a true flag links the first setup step back to about you', () => {
  renderPage(true);
  expect(screen.getByRole('link', { name: 'Back' }).getAttribute('href')).toBe(
    '/about-you'
  );
  expect(screen.getByRole('list', { name: 'Setup steps' })).toBeTruthy();
});

test('an extra workspace hides the about you step and keeps Cancel', () => {
  searchState.value = 'existing=1';
  renderPage(true, true);
  expect(screen.queryByRole('link', { name: 'Back' })).toBeNull();
  expect(screen.getByText('Step 1 of 3 · Workspace')).toBeTruthy();
  expect(screen.queryByText('About you')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
  expect(routerState.push).toHaveBeenCalledWith('/workbooks');
});

test('billing off does not render a plan sentence', () => {
  render(
    <Provider store={makeStore()}>
      <CapabilitiesProvider initial={ossFixture as never} source="backend">
        <V3Provider initial>
          <CreateWorkspacePage />
        </V3Provider>
      </CapabilitiesProvider>
    </Provider>
  );
  expect(screen.queryByText(LATER_SENTENCE)).toBeNull();
  expect(screen.queryByText(TRIAL_SENTENCE)).toBeNull();
});


test('the URL field takes a typed slug and sends it on create', async () => {
  renderPage(true);
  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'North' },
  });
  fireEvent.change(screen.getByLabelText('Workspace URL'), {
    target: { value: 'North GTM!' },
  });
  const url = screen.getByLabelText('Workspace URL') as HTMLInputElement;
  expect(url.value).toBe('north-gtm-');
  expect(
    screen.getByText('Type a URL. Lowercase letters, numbers and dashes.')
  ).toBeTruthy();
  fireEvent.change(url, { target: { value: 'north-gtm' } });
  expect(await screen.findByText('north-gtm is free.')).toBeTruthy();
  // The name no longer drives a typed URL.
  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'South' },
  });
  expect(url.value).toBe('north-gtm');
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  await vi.waitFor(() =>
    expect(api.createWorkspace).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'South', slug: 'north-gtm' })
    )
  );
});

test('a reserved URL offers suggestions and blocks create', async () => {
  api.checkWorkspaceSlug.mockImplementation(async (slug: string) =>
    slug === 'settings'
      ? { available: false, reason: 'reserved' }
      : { available: true }
  );
  renderPage(true);
  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'Settings' },
  });
  expect(await screen.findByText(RESERVED_HINT)).toBeTruthy();
  const create = screen.getByRole('button', {
    name: 'Create workspace',
  }) as HTMLButtonElement;
  expect(create.disabled).toBe(true);
  fireEvent.click(screen.getByRole('button', { name: 'settings-gtm' }));
  expect(
    (screen.getByLabelText('Workspace URL') as HTMLInputElement).value
  ).toBe('settings-gtm');
  expect(await screen.findByText('settings-gtm is free.')).toBeTruthy();
  expect(create.disabled).toBe(false);
});

test('a 409 on create shows the taken message on the URL field', async () => {
  api.createWorkspace.mockRejectedValueOnce({ status: 409 });
  renderPage(true);
  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'North' },
  });
  expect(await screen.findByText('north is free.')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  expect(
    await screen.findByText(
      'The URL localhost:3000/north is taken by another workspace. Try north-2 or pick another.'
    )
  ).toBeTruthy();
  expect(screen.queryByText('The workspace was not created')).toBeNull();
});

test('from sign-up, names the workspace sign-up made instead of creating a second', async () => {
  searchState.value = 'signup=1';
  renderPage(true, true);
  expect(screen.getByRole('heading', { name: 'Name your workspace' })).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'North' },
  });
  expect(await screen.findByText('north is free.')).toBeTruthy();
  const form = screen.getByRole('button', { name: 'Continue' }).closest('form')!;
  fireEvent.submit(form);
  fireEvent.submit(form);
  expect(await screen.findByLabelText('RichAPI key')).toBeTruthy();
  expect(api.createWorkspace).not.toHaveBeenCalled();
  expect(api.updateWorkspace).toHaveBeenCalledTimes(1);
  expect(api.updateWorkspace).toHaveBeenCalledWith('w1', { name: 'North', slug: 'north' });
  expect(workspaceStorage.setWorkspaceInStorage).toHaveBeenCalledWith('w1');
});

const nameInput = () =>
  screen.getByLabelText('Workspace name') as HTMLInputElement;
const own: Ws = { ...workspaceRecord, name: 'Ann Workspace', slug: 'ann-9' };
const meCalls = () =>
  fetchMock.mock.calls.filter(([url]) => String(url).endsWith('/users/me'))
    .length;

test('from sign-up, the name is filled in and Continue without a change saves nothing', async () => {
  searchState.value = 'signup=1&goal=search';
  renderPage(true, false, [own]);
  expect(nameInput().value).toBe('Ann Workspace');
  expect(
    (screen.getByLabelText('Workspace URL') as HTMLInputElement).value
  ).toBe('ann-9');
  expect(screen.getByText(TRIAL_SENTENCE)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/onboarding?goal=search')
  );
  // Its own URL would read as taken, which would block the button.
  expect(api.checkWorkspaceSlug).not.toHaveBeenCalled();
  expect(api.updateWorkspace).not.toHaveBeenCalled();
  expect(api.createWorkspace).not.toHaveBeenCalled();
});

test('from sign-up, Skip goes on without saving', async () => {
  searchState.value = 'signup=1&goal=ai';
  renderPage(true, false, [own]);
  fireEvent.change(nameInput(), { target: { value: 'Half typed' } });
  fireEvent.click(screen.getByRole('button', { name: 'Skip' }));
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/onboarding?goal=ai')
  );
  expect(api.updateWorkspace).not.toHaveBeenCalled();
  expect(workspaceStorage.setWorkspaceInStorage).toHaveBeenCalledWith('w1');
});

test('from sign-up with no workspace, one reload finds it and it is renamed', async () => {
  searchState.value = 'signup=1';
  reloaded = [own];
  renderPage(true, false, []);
  expect(
    await screen.findByRole('heading', { name: 'Name your workspace' })
  ).toBeTruthy();
  expect(nameInput().value).toBe('Ann Workspace');
  expect(meCalls()).toBe(1);
});

test('from sign-up with no workspace after the reload, it creates one without an organization', async () => {
  searchState.value = 'signup=1&goal=list';
  reloaded = [];
  renderPage(true, false, []);
  expect(screen.queryByRole('button', { name: 'Skip' })).toBeNull();
  fireEvent.change(nameInput(), { target: { value: 'North' } });
  await screen.findByText('north is free.');
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  await waitFor(() => expect(api.createWorkspace).toHaveBeenCalledTimes(1));
  expect(api.createWorkspace).toHaveBeenCalledWith({
    name: 'North',
    baseUrl: window.location.origin,
    slug: 'north',
  });
  await waitFor(() =>
    expect(routerState.push).toHaveBeenCalledWith('/onboarding?goal=list')
  );
});

test('from sign-up, it does not create while the reload fails', async () => {
  searchState.value = 'signup=1';
  reloaded = 'down';
  renderPage(true, false, []);
  fireEvent.change(nameInput(), { target: { value: 'North' } });
  await screen.findByText('north is free.');
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  // Three tries take 2 seconds.
  expect(
    await screen.findByText('The workspace was not created', undefined, {
      timeout: 4000,
    })
  ).toBeTruthy();
  expect(nameInput().value).toBe('North');
  expect(api.createWorkspace).not.toHaveBeenCalled();
});

test('from sign-up, a create whose answer was lost is renamed on the next try', async () => {
  searchState.value = 'signup=1';
  reloaded = [];
  api.createWorkspace.mockRejectedValueOnce({ status: 0 });
  renderPage(true, false, []);
  fireEvent.change(nameInput(), { target: { value: 'North' } });
  await screen.findByText('north is free.');
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  await screen.findByText('The workspace was not created');
  reloaded = [own];
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  await waitFor(() =>
    expect(api.updateWorkspace).toHaveBeenCalledWith('w1', {
      name: 'North',
      slug: 'north',
    })
  );
  expect(api.createWorkspace).toHaveBeenCalledTimes(1);
});

test('someone who only joined a workspace creates their own outside its organization', async () => {
  searchState.value = 'existing=1';
  renderPage(true, false, [{ ...workspaceRecord, role: 'ADMIN' }]);
  expect(screen.getByText(TRIAL_SENTENCE)).toBeTruthy();
  fireEvent.change(nameInput(), { target: { value: 'North' } });
  await screen.findByText('north is free.');
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  await waitFor(() => expect(api.createWorkspace).toHaveBeenCalledTimes(1));
  expect(api.createWorkspace.mock.calls[0][0]).not.toHaveProperty(
    'organisationId'
  );
});

test('an owner whose active workspace is a joined one does not use its organization', async () => {
  searchState.value = 'existing=1';
  renderPage(true, false, [
    { ...workspaceRecord, role: 'ADMIN' },
    { ...own, id: 'w2', orgId: 'org-2' },
  ]);
  expect(screen.getByText(LATER_SENTENCE)).toBeTruthy();
  fireEvent.change(nameInput(), { target: { value: 'North' } });
  await screen.findByText('north is free.');
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  await waitFor(() => expect(api.createWorkspace).toHaveBeenCalledTimes(1));
  expect(api.createWorkspace.mock.calls[0][0]).not.toHaveProperty(
    'organisationId'
  );
});

test('from sign-up, someone who only joined a workspace goes to its workbooks', async () => {
  searchState.value = 'signup=1';
  renderPage(true, false, [{ ...workspaceRecord, role: 'VIEWER' }]);
  await waitFor(() =>
    expect(routerState.replace).toHaveBeenCalledWith('/workbooks')
  );
  expect(screen.queryByRole('button', { name: 'Create workspace' })).toBeNull();
  expect(api.createWorkspace).not.toHaveBeenCalled();
});

test('self-host sign-up keeps an empty name field and no Skip', () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  searchState.value = 'signup=1';
  renderPage(true, true, [own]);
  expect(screen.getByRole('heading', { name: 'Name your workspace' })).toBeTruthy();
  expect(nameInput().value).toBe('');
  expect(screen.queryByRole('button', { name: 'Skip' })).toBeNull();
});


test('self-hosted still shows the RichAPI key step after create', async () => {
  vi.stubEnv('NEXT_PUBLIC_TEXAU_EDITION', 'oss');
  render(
    <Provider store={makeStore()}>
      <CapabilitiesProvider initial={ossFixture as never} source="backend">
        <V3Provider initial>
          <CreateWorkspacePage />
        </V3Provider>
      </CapabilitiesProvider>
    </Provider>
  );
  fireEvent.change(screen.getByLabelText('Workspace name'), {
    target: { value: 'North' },
  });
  await screen.findByText('north is free.');
  fireEvent.click(screen.getByRole('button', { name: 'Create workspace' }));
  expect(await screen.findByText('RichAPI key (optional)')).toBeTruthy();
  expect(api.createWorkspace).toHaveBeenCalledOnce();
  expect(fetchMock.mock.calls.some(([url]) => String(url).includes('/billing/'))).toBe(false);
  expect(routerState.push).not.toHaveBeenCalled();
});

test('a failed availability lookup announces its status and lets the server validate', async () => {
  api.checkWorkspaceSlug.mockRejectedValueOnce(new Error('down'));
  renderPage(true);
  fireEvent.change(screen.getByLabelText('Workspace name'), { target: { value: 'North' } });
  const status = await screen.findByText(/Could not check this URL/);
  expect(status.getAttribute('aria-live')).toBe('polite');
  const create = screen.getByRole('button', { name: 'Create workspace' });
  expect(create.hasAttribute('disabled')).toBe(false);
  fireEvent.click(create);
  await vi.waitFor(() => expect(api.createWorkspace).toHaveBeenCalledTimes(1));
});
