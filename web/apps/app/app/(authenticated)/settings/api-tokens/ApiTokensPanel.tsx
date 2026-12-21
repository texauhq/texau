'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import { canManageWorkspaceTokens } from '@/lib/agentTokens';
import { useV3 } from '@/providers/V3Provider';
import {
  type AgentToken,
  errorMessage,
  useAgentTokensApi,
} from '@/services/agentTokensApi';
import { useMembersApi } from '@/services/membersApi';
import { Button } from '@repo/design-system/components/ui/button';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { Plus } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { Banner } from '../../../(unauthenticated)/components/AuthFrame';
import { CreateTokenDialog } from './CreateTokenDialog';
import { McpSetupGuide } from './McpSetupGuide';
import { RevokeTokenDialog } from './RevokeTokenDialog';
import { TokenRevealDialog } from './TokenRevealDialog';
import { TokenTable } from './TokenTable';

type Load<T> = T | 'loading' | { error: string };

const isError = <T,>(value: Load<T>): value is { error: string } =>
  typeof value === 'object' && value !== null && 'error' in value;

// Members are fetched for owner names only. The token list carries a user id,
// not a name.
const MEMBER_PAGE = 100;
const MEMBER_PAGES_MAX = 20;

function markRevoked(list: Load<AgentToken[]>, id: string, at: string) {
  if (!Array.isArray(list)) {
    return list;
  }
  return list.map((token) =>
    token.id === id
      ? { ...token, status: 'revoked' as const, revokedAt: at }
      : token
  );
}

function LoadingRows() {
  return (
    <div className="flex flex-col gap-2" aria-busy="true" aria-live="polite">
      <span className="sr-only">Loading tokens</span>
      <Skeleton className="h-12 w-full" />
      <Skeleton className="h-12 w-full" />
    </div>
  );
}

export function ApiTokensPanel() {
  const v3 = useV3();
  const api = useAgentTokensApi();
  const { getMembers } = useMembersApi();
  const { currentWorkspace, workspaces } = useWorkspace();
  const role = currentWorkspace?.role ?? null;
  const isAdmin = canManageWorkspaceTokens(role);
  const workspaceId = currentWorkspace?.id ?? null;

  const [own, setOwn] = useState<Load<AgentToken[]>>('loading');
  const [all, setAll] = useState<Load<AgentToken[]>>('loading');
  const [names, setNames] = useState<Load<Record<string, string>>>('loading');
  const [attempt, setAttempt] = useState(0);
  const [dialog, setDialog] = useState<
    | { kind: 'create' }
    | { kind: 'revoke'; token: AgentToken; ownerName?: string }
    | null
  >(null);
  // The plaintext token. Component state only: never Redux, storage, the URL,
  // logs or analytics. Cleared when the dialog closes.
  const [reveal, setReveal] = useState<{ name: string; token: string } | null>(
    null
  );
  const [notice, setNotice] = useState('');
  const createButton = useRef<HTMLButtonElement>(null);

  // biome-ignore lint/correctness/useExhaustiveDependencies: attempt re-runs the load
  useEffect(() => {
    if (!api.isAuthReady) {
      return;
    }
    let live = true;
    setOwn('loading');
    api.listOwn().then(
      (list) => live && setOwn(list),
      (error) =>
        live &&
        setOwn({ error: errorMessage(error, 'The server did not answer.') })
    );
    return () => {
      live = false;
    };
  }, [api.isAuthReady, api.listOwn, attempt]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: attempt re-runs the load
  useEffect(() => {
    if (!api.isAuthReady || !isAdmin || !workspaceId) {
      return;
    }
    let live = true;
    setAll('loading');
    api.listWorkspace(workspaceId).then(
      (list) => live && setAll(list),
      (error) =>
        live &&
        setAll({ error: errorMessage(error, 'The server did not answer.') })
    );
    return () => {
      live = false;
    };
  }, [api.isAuthReady, api.listWorkspace, isAdmin, workspaceId, attempt]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: getMembers is a new function each render; attempt re-runs the load
  useEffect(() => {
    if (!api.isAuthReady || !isAdmin || !workspaceId) {
      return;
    }
    let live = true;
    setNames('loading');
    (async () => {
      const found: Record<string, string> = {};
      for (let page = 1; page <= MEMBER_PAGES_MAX; page += 1) {
        const response = await getMembers({ page, limit: MEMBER_PAGE });
        for (const member of response.data ?? []) {
          const full = [member.user?.firstName, member.user?.lastName]
            .filter(Boolean)
            .join(' ')
            .trim();
          found[member.userId] = full || member.user?.email || 'Unnamed member';
        }
        const pages = response.pagination?.totalPages ?? 1;
        if (page >= pages || (response.data ?? []).length === 0) {
          break;
        }
      }
      return found;
    })().then(
      (found) => live && setNames(found),
      () => live && setNames({ error: 'names' })
    );
    return () => {
      live = false;
    };
  }, [api.isAuthReady, isAdmin, workspaceId, attempt]);

  const now = new Date();
  const reload = () => setAttempt((value) => value + 1);

  const ownIds = useMemo(
    () => new Set(Array.isArray(own) ? own.map((token) => token.id) : []),
    [own]
  );

  const ownerName = (token: AgentToken): string => {
    if (ownIds.has(token.id)) {
      return 'You';
    }
    if (names === 'loading') {
      return 'Loading';
    }
    if (isError(names)) {
      return 'Name not available';
    }
    return names[token.userId] ?? 'Former member';
  };

  const showWorkspaceColumn =
    Array.isArray(own) &&
    own.some((token) => token.workspaceId !== workspaceId);
  const workspaceName = (token: AgentToken) =>
    workspaces.find((item) => item.id === token.workspaceId)?.name ??
    'Another workspace';

  const readOnly = Boolean(currentWorkspace?.isReadOnly);
  const canCreate = Boolean(currentWorkspace) && !readOnly;

  const focusCreate = () => {
    requestAnimationFrame(() => createButton.current?.focus());
  };

  const onRevoked = (id: string) => {
    const at = new Date().toISOString();
    setOwn((list) => markRevoked(list, id, at));
    setAll((list) => markRevoked(list, id, at));
    setNotice('Token revoked.');
  };

  const createAction = (
    <Button
      ref={createButton}
      type="button"
      disabled={!canCreate}
      onClick={() => {
        setNotice('');
        setDialog({ kind: 'create' });
      }}
    >
      <Plus aria-hidden="true" className="size-4" />
      Create token
    </Button>
  );

  return (
    <div
      className={`flex flex-col gap-6 text-foreground ${v3 ? 'p-0' : 'p-6'}`}
    >
      <header className="flex items-start gap-4">
        <div className="flex grow flex-col gap-1">
          {v3 ? (
            <h2 className="font-semibold text-base">API tokens</h2>
          ) : (
            <h1 className="font-semibold text-xl">API tokens</h1>
          )}
          <p className="text-muted-foreground text-sm">
            Personal access tokens let a script or an AI agent call the TexAu
            API as you, in one workspace.
          </p>
        </div>
        {createAction}
      </header>

      <output aria-live="polite" className="sr-only">
        {notice}
      </output>

      {readOnly ? (
        <Banner kind="warn" title="This workspace is read-only">
          Tokens cannot be created for it, and its existing tokens are refused
          until it is writable again.
        </Banner>
      ) : null}
      {currentWorkspace ? null : (
        <Banner kind="warn" title="No workspace selected">
          Choose a workspace to create a token for it.
        </Banner>
      )}

      <section aria-labelledby="own-tokens" className="flex flex-col gap-3">
        <h3 id="own-tokens" className="font-medium text-sm">
          Your tokens
        </h3>
        {own === 'loading' ? <LoadingRows /> : null}
        {isError(own) ? (
          <Banner
            title="Could not load your tokens"
            action={
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={reload}
              >
                Try again
              </Button>
            }
          >
            {own.error}
          </Banner>
        ) : null}
        {Array.isArray(own) && own.length === 0 ? (
          <div className="flex flex-col items-start gap-2 rounded-lg border border-border p-6">
            <h4 className="font-medium">No tokens yet</h4>
            <p className="text-muted-foreground text-sm">
              A personal access token lets a script or an AI agent, such as a
              local MCP bridge, use the TexAu API as you. Each token works in
              one workspace, with only the permissions you choose, until it
              expires or you revoke it.
            </p>
          </div>
        ) : null}
        {Array.isArray(own) && own.length > 0 ? (
          <div className="rounded-lg border border-border">
            <TokenTable
              label="Your tokens"
              tokens={own}
              now={now}
              workspaceName={showWorkspaceColumn ? workspaceName : undefined}
              onRevoke={(token) => {
                setNotice('');
                setDialog({ kind: 'revoke', token });
              }}
            />
          </div>
        ) : null}
      </section>

      <McpSetupGuide title="How to connect an AI assistant" />

      {isAdmin && workspaceId ? (
        <section aria-labelledby="all-tokens" className="flex flex-col gap-3">
          <div className="flex flex-col gap-1">
            <h3 id="all-tokens" className="font-medium text-sm">
              All tokens in this workspace
            </h3>
            <p className="text-muted-foreground text-xs">
              As an admin or owner you can revoke any member's token here.
            </p>
          </div>
          {all === 'loading' ? <LoadingRows /> : null}
          {isError(all) ? (
            <Banner
              title="Could not load the workspace's tokens"
              action={
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={reload}
                >
                  Try again
                </Button>
              }
            >
              {all.error}
            </Banner>
          ) : null}
          {isError(names) && Array.isArray(all) && all.length > 0 ? (
            <Banner kind="warn" title="Owner names could not be loaded">
              The member list did not load, so owners other than you are not
              named.
            </Banner>
          ) : null}
          {Array.isArray(all) && all.length === 0 ? (
            <p className="rounded-lg border border-border p-6 text-muted-foreground text-sm">
              No one in this workspace has created a token.
            </p>
          ) : null}
          {Array.isArray(all) && all.length > 0 ? (
            <div className="rounded-lg border border-border">
              <TokenTable
                label="All tokens in this workspace"
                tokens={all}
                now={now}
                ownerName={ownerName}
                onRevoke={(token) => {
                  setNotice('');
                  setDialog({
                    kind: 'revoke',
                    token,
                    ownerName: ownIds.has(token.id)
                      ? undefined
                      : ownerName(token),
                  });
                }}
              />
            </div>
          ) : null}
        </section>
      ) : null}

      {dialog?.kind === 'create' && currentWorkspace ? (
        <CreateTokenDialog
          workspace={{
            id: currentWorkspace.id,
            name: currentWorkspace.name,
            role: currentWorkspace.role,
          }}
          onClose={() => setDialog(null)}
          onCreated={(meta, token) => {
            setDialog(null);
            setOwn((list) => (Array.isArray(list) ? [meta, ...list] : [meta]));
            if (meta.workspaceId === workspaceId) {
              setAll((list) => (Array.isArray(list) ? [meta, ...list] : list));
            }
            setReveal({ name: meta.name, token });
          }}
        />
      ) : null}

      {dialog?.kind === 'revoke' ? (
        <RevokeTokenDialog
          token={dialog.token}
          ownerName={dialog.ownerName}
          onClose={() => setDialog(null)}
          onRevoked={onRevoked}
        />
      ) : null}

      {reveal ? (
        <TokenRevealDialog
          name={reveal.name}
          token={reveal.token}
          onClose={() => {
            setReveal(null);
            setNotice('Token created.');
            focusCreate();
          }}
        />
      ) : null}
    </div>
  );
}
