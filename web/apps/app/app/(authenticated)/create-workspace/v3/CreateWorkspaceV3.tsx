'use client';

import { SetupSteps } from '@/components/v3/setup/SetupSteps';
import { isHosted } from '@/lib/edition';
import { withRetry } from '@/lib/ensureAccount';
import { knownGoal, ownOrganizationId, ownedBy } from '@/lib/ownWorkspace';
import { appHost } from '@/lib/publicUrls';
import { autoSlug, isSlugShape } from '@/lib/slug';
import {
  useBillingEnabled,
  useCapabilities,
} from '@/providers/CapabilitiesProvider';
import { createApiClient } from '@/services/apiClient';
import {
  type ProviderKeyTest,
  useIntegrationsApi,
} from '@/services/integrationsApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { selectActiveWorkspaceOrganizationId, selectUserWorkspaces } from '@/store/selectors';
import { refreshUserData, setUserData } from '@/store/slices/userSlice';
import { setActiveWorkspace } from '@/store/slices/workspaceSlice';
import type { AppDispatch, UserResponse, Workspace } from '@/store/types';
import { setWorkspaceInStorage } from '@/utils/workspace';
import { useAuth } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { toast } from '@repo/design-system/components/ui/sonner';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import {
  AuthFrame,
  Banner,
} from '../../../(unauthenticated)/components/AuthFrame';

const TRIAL_SENTENCE = 'Starts with a 14-day trial. No card needed.';
const LATER_SENTENCE =
  'No credits included. Choose a plan to run enrichments here.';
const SLUG_DEBOUNCE_MS = 300;

// 'unknown' when the check fails: the create route still validates. 'conflict' when the
// create call answers 409 because another workspace took the slug first.
type SlugState =
  | 'empty'
  | 'own'
  | 'checking'
  | 'free'
  | 'taken'
  | 'reserved'
  | 'bad'
  | 'unknown'
  | 'conflict';

const SLUG_ERRORS: SlugState[] = ['taken', 'reserved', 'bad', 'conflict'];
const SLUG_REASONS: Record<string, SlugState> = {
  invalid: 'bad',
  reserved: 'reserved',
  taken: 'taken',
};
const NON_SLUG_INPUT = /[^a-z0-9-]+/g;
const LEADING_DASHES = /^-+/;

// What the key area shows (auth.js keyArea()).
export type KeyState =
  | 'empty'
  | 'typed'
  | 'testing'
  | 'ok'
  | 'zero'
  | 'bad'
  | 'error';

export function keyStateOf(result: ProviderKeyTest): KeyState {
  if (!result.ok) {
    return 'bad';
  }
  return result.balance === 0 ? 'zero' : 'ok';
}

// Copy from the prototype (auth.js slugHint and Settings-Profile.html).
function slugHint(slug: string, state: SlugState): string {
  switch (state) {
    case 'empty':
    case 'own':
      return 'Lowercase letters, numbers and dashes. You can change it later.';
    case 'checking':
      return `Checking ${slug}`;
    case 'free':
      return `${slug} is free.`;
    case 'taken':
      return `${slug} is taken. Try`;
    case 'reserved':
      return `${slug} is reserved by TexAu. Try`;
    case 'bad':
      return 'Type a URL. Lowercase letters, numbers and dashes.';
    case 'conflict':
      return `The URL ${appHost()}${slug} is taken by another workspace. Try ${slug}-2 or pick another.`;
    default:
      return 'Could not check this URL. It is checked again when you create.';
  }
}

// What the user typed in the URL field: lowercase, other characters become dashes.
function cleanSlugInput(value: string): string {
  return value
    .toLowerCase()
    .replace(NON_SLUG_INPUT, '-')
    .replace(LEADING_DASHES, '')
    .slice(0, 40);
}

// The Start screen, with what it needs from the steps before it.
function startPath(
  existing: boolean,
  goal: string | null,
  keys?: 'saved' | 'skipped'
): string {
  const query = new URLSearchParams();
  if (existing) {
    query.set('existing', '1');
  }
  if (keys) {
    query.set('keys', keys);
  }
  const known = knownGoal(goal);
  if (known) {
    query.set('goal', known);
  }
  return query.size > 0 ? `/onboarding?${query}` : '/onboarding';
}

function SkipKeyStep({ next }: { readonly next: string }) {
  const router = useRouter();
  useEffect(() => {
    router.push(next);
  }, [router, next]);
  return null;
}

function KeyStep({
  workspace,
  existing,
  goal,
}: {
  readonly workspace: string;
  readonly existing: boolean;
  readonly goal: string | null;
}) {
  const router = useRouter();
  const { testProviderKey, getProviders, addApiKey } = useIntegrationsApi();
  const [key, setKey] = useState('');
  const [state, setState] = useState<KeyState>('empty');
  const [saving, setSaving] = useState(false);
  const [saveFailed, setSaveFailed] = useState(false);
  const next = startPath(existing, goal, 'saved');
  const skip = startPath(existing, goal, 'skipped');

  async function test(): Promise<KeyState> {
    setState('testing');
    let result: KeyState;
    try {
      result = keyStateOf(
        await testProviderKey({ provider: 'richapi', key: key.trim() })
      );
    } catch {
      result = 'error';
    }
    setState(result);
    return result;
  }

  async function save() {
    if (state === 'testing' || saving) {
      return;
    }
    if (!key.trim()) {
      router.push(skip);
      return;
    }
    // Save tests first, like the prototype.
    const tested = state === 'ok' || state === 'zero' ? state : await test();
    if (tested !== 'ok' && tested !== 'zero') {
      return;
    }
    setSaving(true);
    setSaveFailed(false);
    try {
      const providers = await getProviders();
      const richapi = providers.data.find((p) => p.packageKey === 'richapi');
      if (!richapi) {
        throw new Error('RichAPI provider missing');
      }
      await addApiKey({
        packageId: richapi.id,
        credentials: { api_key: key.trim() },
        keyName: 'RichAPI key',
      });
    } catch {
      setSaveFailed(true);
      setSaving(false);
      return;
    }
    toast('RichAPI key saved');
    router.push(next);
  }

  return (
    <AuthFrame
      embedded
      title="RichAPI key (optional)"
      sub="You need a RichAPI key to find leads and enrich rows. Your provider bills the key owner."
      top={
        <>
          <SetupSteps current="Keys" existing={existing} />
          <Banner kind="ok" title={`${workspace} is ready`}>
            You can add a key later in Settings.
          </Banner>
        </>
      }
    >
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
      >
        {saveFailed ? (
          <Banner title="The key did not save">
            The server did not answer. Your key is still here. Try again.
          </Banner>
        ) : null}
        <div className="flex flex-col gap-1.5">
          <label htmlFor="ob-k" className="font-medium text-sm">
            RichAPI key
          </label>
          <Input
            id="ob-k"
            type="password"
            autoComplete="off"
            placeholder="rk_live_"
            value={key}
            aria-invalid={state === 'bad'}
            onChange={(event) => {
              setKey(event.target.value);
              setState(event.target.value.trim() ? 'typed' : 'empty');
            }}
          />
          <p className="text-muted-foreground text-xs">
            {state === 'testing'
              ? 'Testing with one lookup. Nothing is charged.'
              : 'Find it in your RichAPI dashboard under API keys.'}
          </p>
        </div>
        {state === 'ok' ? (
          <Banner kind="ok" title="Key works">
            Stored encrypted. Nobody sees it again after this.
          </Banner>
        ) : null}
        {state === 'zero' ? (
          <Banner kind="warn" title="Key works, but its RichAPI balance is 0">
            You can save it and set up tables now. Enrichment columns wait until
            you top up in RichAPI.
          </Banner>
        ) : null}
        {state === 'bad' ? (
          <Banner
            kind="warn"
            title="RichAPI did not accept this key"
            action={
              <Button type="button" size="sm" variant="outline" onClick={test}>
                Test again
              </Button>
            }
          >
            Check for a missing character, or make a new key in RichAPI.
          </Banner>
        ) : null}
        {state === 'error' ? (
          <Banner
            title="Could not test this key"
            action={
              <Button type="button" size="sm" variant="outline" onClick={test}>
                Test again
              </Button>
            }
          >
            The server did not answer. Nothing was charged.
          </Banner>
        ) : null}
        {state === 'empty' || state === 'typed' || state === 'testing' ? (
          <div>
            <Button
              type="button"
              variant="outline"
              disabled={state !== 'typed'}
              aria-busy={state === 'testing'}
              onClick={test}
            >
              {state === 'testing' ? 'Testing' : 'Test key'}
            </Button>
          </div>
        ) : null}
        <p className="text-muted-foreground text-xs">
          Without a key, you can import lists, use formulas and receive webhooks.
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          {key.trim() ? (
            <>
              <Button asChild variant="ghost">
                <Link href={skip}>Skip for now</Link>
              </Button>
              <Button type="submit" disabled={saving} aria-busy={saving}>
                {saving ? 'Saving' : 'Save and continue'}
              </Button>
            </>
          ) : (
            <Button asChild>
              <Link href={skip}>Continue without a key</Link>
            </Button>
          )}
        </div>
      </form>
    </AuthFrame>
  );
}

export function CreateWorkspaceV3() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const existing = searchParams.get('existing') === '1';
  const goal = searchParams.get('goal');
  const signup = searchParams.get('signup') === '1';
  const hosted = isHosted();
  const { richApiRequired } = useCapabilities();
  // null until the user types: the field then shows the name of the sign-up workspace.
  const [typedName, setTypedName] = useState(searchParams.get('name'));
  const [created, setCreated] = useState<string | null>(null);
  // null while the URL follows the name. Set once the user types in the URL field.
  const [typedSlug, setTypedSlug] = useState<string | null>(null);
  const [checked, setChecked] = useState<{ slug: string; state: SlugState }>();
  const [creating, setCreating] = useState(false);
  // State lags a render, so a double submit would POST twice and make two workspaces.
  const inFlight = useRef(false);
  const [createError, setCreateError] = useState(false);
  const [nameError, setNameError] = useState(false);
  const { checkWorkspaceSlug, createWorkspace, updateWorkspace, isAuthReady } =
    useWorkspaceTablesApi();
  const activeOrgId = useSelector(selectActiveWorkspaceOrganizationId);
  const workspaces = useSelector(selectUserWorkspaces);
  // Self-host keeps adding workspaces to the active organization.
  const orgId = hosted
    ? ownOrganizationId(workspaces, activeOrgId)
    : activeOrgId;
  // Sign-up already made one workspace for the new user. Name that one instead of adding a second.
  function signupWorkspaceIn(list: Workspace[]): Workspace | null {
    const owned = ownedBy(list);
    return signup && owned.length === 1 && (hosted || list.length === 1)
      ? owned[0]
      : null;
  }
  const signupWorkspace = signupWorkspaceIn(workspaces);
  const name = typedName ?? (hosted ? signupWorkspace?.name : null) ?? '';
  const ownSlug = hosted ? signupWorkspace?.slug : undefined;
  const nameKept = hosted && name.trim() === signupWorkspace?.name;
  const dispatch = useDispatch<AppDispatch>();
  const { getToken } = useAuth();
  const slug = typedSlug ?? (nameKept ? (ownSlug ?? '') : autoSlug(name));
  const slugState =
    !slug ? 'empty' : slug === ownSlug ? 'own' : !isSlugShape(slug) ? 'bad' : checked?.slug === slug ? checked.state : 'checking';
  const available =
    slugState === 'free' || slugState === 'unknown' || slugState === 'own';
  const billing = useBillingEnabled();

  // Set while sign-up has no workspace yet: the user as the server knows it now.
  const reload = useRef<Promise<Workspace[] | null> | null>(null);
  // It does not use the thunk: a failed refresh there replaces this form with the error screen.
  function reloadWorkspaces(): Promise<Workspace[] | null> {
    reload.current ??= withRetry(async (signal) =>
      createApiClient((await getToken()) ?? '').get<UserResponse>('/users/me', {
        signal,
      })
    ).then(
      ({ data }) => {
        dispatch(setUserData(data.data));
        return data.data.Workspace ?? [];
      },
      () => {
        reload.current = null;
        return null;
      }
    );
    return reload.current;
  }

  // The workspace can be missing when sign-up was interrupted. Loading the user repairs it.
  const missing = hosted && signup && workspaces.length === 0;
  useEffect(() => {
    if (missing) {
      void reloadWorkspaces();
    }
    // biome-ignore lint/correctness/useExhaustiveDependencies: one reload per visit
  }, [missing]);

  // signup=1 never adds a workspace for someone who has one. Without one clear workspace to
  // name (they only joined one, or own several), setup is done.
  const nothingToName =
    hosted &&
    signup &&
    workspaces.length > 0 &&
    !signupWorkspace &&
    !creating &&
    created === null;
  useEffect(() => {
    if (nothingToName) {
      router.replace('/workbooks');
    }
  }, [nothingToName, router]);

  useEffect(() => {
    if (!isAuthReady || !isSlugShape(slug) || slug === ownSlug) {
      return;
    }
    let live = true;
    setChecked(undefined);
    const timer = setTimeout(() => {
      checkWorkspaceSlug(slug).then(
        (result) => {
          if (live) {
            setChecked({
              slug,
              state: result.available
                ? 'free'
                : (SLUG_REASONS[result.reason ?? 'taken'] ?? 'taken'),
            });
          }
        },
        () => live && setChecked({ slug, state: 'unknown' })
      );
    }, SLUG_DEBOUNCE_MS);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [slug, ownSlug, isAuthReady, checkWorkspaceSlug]);

  // Go on with the sign-up workspace as it is.
  function keepWorkspace(workspace: Workspace) {
    setWorkspaceInStorage(workspace.id);
    dispatch(setActiveWorkspace(workspace.id));
    setCreated(workspace.name);
  }

  async function onCreate() {
    if (inFlight.current) {
      return;
    }
    if (!name.trim()) {
      setNameError(true);
      return;
    }
    // A name with no Latin letters or digits gives no URL. Create anyway: the backend picks one.
    if (slug !== '' && !available) {
      return;
    }
    if (signupWorkspace && nameKept && slug === (ownSlug ?? '')) {
      keepWorkspace(signupWorkspace);
      return;
    }
    inFlight.current = true;
    setCreating(true);
    setCreateError(false);
    let id: string;
    try {
      let target = signupWorkspace;
      if (missing) {
        const found = await reloadWorkspaces();
        if (!found) {
          throw new Error('The workspace list did not load');
        }
        target = signupWorkspaceIn(found);
        if (!target && found.length > 0) {
          router.replace('/workbooks');
          return;
        }
      }
      if (target) {
        await updateWorkspace(target.id, {
          name: name.trim(),
          ...(slug === '' ? {} : { slug }),
        });
        id = target.id;
      } else {
        const result = await createWorkspace({
          name: name.trim(),
          ...(orgId ? { organisationId: orgId } : {}),
          baseUrl: window.location.origin,
          ...(slug === '' ? {} : { slug }),
        });
        id = result.data.id;
      }
    } catch (error) {
      // The create may have worked even when its answer was lost. Look again before the next try.
      reload.current = null;
      // 409: another workspace took the URL after the check.
      if ((error as { status?: number })?.status === 409) {
        setChecked({ slug, state: 'conflict' });
      } else {
        setCreateError(true);
      }
      inFlight.current = false;
      setCreating(false);
      return;
    }
    setWorkspaceInStorage(id);
    try {
      const token = await getToken();
      if (token) {
        await dispatch(refreshUserData(token)).unwrap();
        dispatch(setActiveWorkspace(id));
      }
    } catch {
      // The workspace exists. The list refreshes on the next load.
    }
    setCreating(false);
    setCreated(name.trim());
  }

  if (created !== null) {
    // Hosted runs on the TexAu key: no key step, same destination as its Skip link.
    if (!richApiRequired) {
      return (
        <SkipKeyStep
          next={startPath(existing, goal)}
        />
      );
    }
    return <KeyStep workspace={created} existing={existing} goal={goal} />;
  }

  if (nothingToName) {
    return null;
  }

  if (creating) {
    return (
      <AuthFrame
        embedded
        title={signupWorkspace ? `Saving ${name.trim()}` : `Creating ${name.trim()}`}
        sub={signupWorkspace ? 'Saving the name and URL.' : 'Setting up the workspace and your role as owner. This takes a few seconds.'}
        top={<SetupSteps current="Workspace" existing={existing} />}
      >
        <div className="flex flex-col gap-2" aria-busy="true">
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-1/2" />
        </div>
      </AuthFrame>
    );
  }

  return (
    <AuthFrame
      embedded
      title={signupWorkspace ? 'Name your workspace' : 'Create a workspace'}
      sub="A workspace holds your workbooks, keys and team. You can invite people later."
      top={<SetupSteps current="Workspace" existing={existing} />}
    >
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          onCreate();
        }}
      >
        {createError ? (
          <Banner title={signupWorkspace ? 'The workspace name did not save' : 'The workspace was not created'}>
            {hosted
              ? 'Try again in a few minutes or contact support.'
              : 'Could not save your changes.'}{' '}
            Your name and URL are still here.
          </Banner>
        ) : null}
        <div className="flex flex-col gap-1.5">
          <label htmlFor="workspace-name" className="font-medium text-sm">
            Workspace name
          </label>
          <Input
            id="workspace-name"
            placeholder="Brightwater Growth"
            value={name}
            aria-invalid={nameError}
            onChange={(event) => {
              setTypedName(event.target.value);
              setNameError(false);
              // An emptied URL field follows the name again.
              if (typedSlug === '') {
                setTypedSlug(null);
              }
            }}
          />
          {nameError ? (
            <p className="text-destructive text-xs" role="alert">
              Name the workspace. Your team sees this name.
            </p>
          ) : null}
        </div>
        <div className="flex flex-col gap-1.5">
          <label htmlFor="workspace-url" className="font-medium text-sm">
            Workspace URL
          </label>
          <Input
            id="workspace-url"
            placeholder="brightwater-growth"
            value={slug}
            aria-invalid={SLUG_ERRORS.includes(slugState)}
            aria-describedby="workspace-url-preview workspace-url-hint"
            onChange={(event) => setTypedSlug(cleanSlugInput(event.target.value))}
          />
          <p id="workspace-url-preview" className="break-all text-muted-foreground text-xs">
            {appHost()}{slug}
          </p>
          <p
            id="workspace-url-hint"
            aria-live="polite"
            className={`text-xs ${SLUG_ERRORS.includes(slugState) ? 'text-destructive' : slugState === 'free' ? 'text-success' : 'text-muted-foreground'}`}
          >
            {slugHint(slug, slugState)}
            {slugState === 'taken' || slugState === 'reserved' ? (
              <>
                {' '}
                {[`${slug}-growth`, `${slug}-gtm`].map((suggestion, i) => (
                  <span key={suggestion}>
                    {i === 1 ? ' or ' : null}
                    <button
                      type="button"
                      className="underline"
                      onClick={() => setTypedSlug(suggestion.slice(0, 40))}
                    >
                      {suggestion}
                    </button>
                  </span>
                ))}
                .
              </>
            ) : null}
          </p>
        </div>
        {billing ? (
          <p className="text-muted-foreground text-sm">
            {ownedBy(workspaces).some((ws) => ws.id !== signupWorkspace?.id)
              ? LATER_SENTENCE
              : TRIAL_SENTENCE}
          </p>
        ) : null}
        <div className="flex justify-end gap-2">
          {existing ? (
            <Button
              type="button"
              variant="ghost"
              onClick={() => router.push('/workbooks')}
            >
              Cancel
            </Button>
          ) : (
            <Button asChild variant="ghost">
              <Link href="/about-you">Back</Link>
            </Button>
          )}
          {hosted && signupWorkspace ? (
            <Button
              type="button"
              variant="ghost"
              onClick={() => keepWorkspace(signupWorkspace)}
            >
              Skip
            </Button>
          ) : null}
          <Button
            type="submit"
            disabled={slug !== '' && !available}
            aria-busy={creating}
          >
            {signupWorkspace ? 'Continue' : 'Create workspace'}
          </Button>
        </div>
      </form>
    </AuthFrame>
  );
}
