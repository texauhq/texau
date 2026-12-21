'use client';

import { AccountFailureBanner } from '../../components/AccountFailureBanner';
import { AuthFrame, Banner } from '../../components/AuthFrame';
import { DeclineInviteDialog } from '../../components/DeclineInviteDialog';
import { isHosted } from '@/lib/edition';
import { type AccountFailure, ensureAccount } from '@/lib/ensureAccount';
import { ownWorkspaceHref } from '@/lib/ownWorkspace';
import { setFlashToast } from '@/lib/flashToast';
import { shortDate } from '@/lib/when';
import { createApiClient } from '@/services/apiClient';
import { acceptInvite } from '@/services/membersApi';
import type { User, UserResponse, Workspace } from '@/services/usersApi';
import {
  getWorkspaceFromStorage,
  setWorkspaceInStorage,
} from '@/utils/workspace';
import { SignOutButton, useAuth, useUser } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Skeleton } from '@repo/design-system/components/ui/skeleton';
import { toast } from '@repo/design-system/components/ui/sonner';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@repo/design-system/components/ui/table';
import { ChevronRight } from 'lucide-react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { type FormEvent, useEffect, useState } from 'react';

// GET /users/invites item (see the legacy select-workspace page).
export type PendingInvite = {
  id: string;
  workspaceId: string;
  role?: string;
  createdAt?: string;
  expiresAt?: string;
  workspace?: { id: string; name: string };
  inviter?: { firstName?: string; lastName?: string };
};

// /users/me does not send a role per workspace yet; show it when it does.
type ListedWorkspace = Workspace & { role?: string };
type JoinableWorkspace = NonNullable<User['availableWorkspaces']>[number];

type Part<T> =
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'ready'; items: T[] };

function inviterName(invite: PendingInvite, unnamed = 'Someone'): string {
  const name =
    `${invite.inviter?.firstName ?? ''} ${invite.inviter?.lastName ?? ''}`.trim();
  return name || unnamed;
}

// OWNER, admin, Member → Owner, Admin, Member.
export function roleWord(role?: string): string {
  const r = (role ?? 'member').toLowerCase();
  return r.charAt(0).toUpperCase() + r.slice(1);
}

function initials(name: string): string {
  return name
    .split(/\s+/)
    .slice(0, 2)
    .map((w) => w.charAt(0).toUpperCase())
    .join('');
}

function Avatar({ name }: { name: string }) {
  return (
    <span
      aria-hidden="true"
      className="grid size-8 shrink-0 place-items-center rounded-full bg-muted font-medium text-xs"
    >
      {initials(name)}
    </span>
  );
}

function inviteLine(invite: PendingInvite): string {
  const sent = invite.createdAt ? shortDate(invite.createdAt) : '';
  const expires = invite.expiresAt ? shortDate(invite.expiresAt) : '';
  return `${inviterName(invite)} invited you as ${roleWord(invite.role)}${sent ? ` on ${sent}` : ''}.${expires ? ` Expires ${expires}.` : ''}`;
}

function wsName(invite: PendingInvite): string {
  return invite.workspace?.name ?? 'the workspace';
}

function Rows() {
  return (
    <div className="flex flex-col gap-2" aria-hidden="true">
      <Skeleton className="h-10 w-full" />
      <Skeleton className="h-10 w-full" />
    </div>
  );
}

function NewWorkspace({ href }: { readonly href: string }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState('');
  const [error, setError] = useState(false);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!name.trim()) {
      setError(true);
      return;
    }
    router.push(`${href}&name=${encodeURIComponent(name.trim())}`);
  }

  return (
    <>
      <Button type="button" onClick={() => setOpen(true)}>
        New workspace
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <form onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>New workspace</DialogTitle>
              <DialogDescription>
                {isHosted()
                  ? 'A new workspace starts empty, with no members.'
                  : 'A new workspace starts with no keys and no members. Keys do not carry over between workspaces.'}
              </DialogDescription>
            </DialogHeader>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="new-ws-name">Name</Label>
              <Input
                id="new-ws-name"
                value={name}
                placeholder="Brightwater EMEA"
                aria-invalid={error}
                onChange={(e) => {
                  setName(e.target.value);
                  setError(false);
                }}
              />
              {error ? (
                <p className="text-destructive text-xs" role="alert">
                  Name the workspace.
                </p>
              ) : null}
            </div>
            <DialogFooter>
              <Button
                type="button"
                variant="ghost"
                onClick={() => setOpen(false)}
              >
                Cancel
              </Button>
              <Button type="submit">Create</Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

export function SelectWorkspaceV3() {
  // No Redux store on unauthenticated routes, so no useApiClient here.
  const { isLoaded, isSignedIn, getToken } = useAuth();
  const { user } = useUser();
  const [workspaces, setWorkspaces] = useState<Part<ListedWorkspace>>({
    state: 'loading',
  });
  const [joinable, setJoinable] = useState<JoinableWorkspace[]>([]);
  const [accountFailure, setAccountFailure] = useState<AccountFailure | null>(
    null
  );
  const [invites, setInvites] = useState<Part<PendingInvite>>({
    state: 'loading',
  });
  const [attempt, setAttempt] = useState(0);
  const [declining, setDeclining] = useState<PendingInvite | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [failed, setFailed] = useState<
    | { kind: 'decline' | 'accept' | 'full'; invite: PendingInvite }
    | { kind: 'join' | 'refused'; workspace: JoinableWorkspace }
    | null
  >(null);
  const hosted = isHosted();
  const goal = useSearchParams().get('goal');
  const current =
    typeof window === 'undefined' ? null : getWorkspaceFromStorage();

  async function client() {
    return createApiClient((await getToken()) ?? '');
  }

  useEffect(() => {
    if (!isLoaded || !isSignedIn) {
      return;
    }
    let live = true;
    setWorkspaces({ state: 'loading' });
    setInvites({ state: 'loading' });
    setJoinable([]);
    setAccountFailure(null);
    void (async () => {
      // Clerk sign-up does not create the backend user; this call does.
      const account = await ensureAccount(getToken, {
        firstName: user?.firstName,
        lastName: user?.lastName,
      });
      if (!live) {
        return;
      }
      if (!account.ok) {
        setAccountFailure(account.reason);
        if (account.reason !== 'temporary') {
          return;
        }
        // Someone who signed up before can still work while sign-up is down.
      }
      const api = await client();
      // Each half fails on its own: a broken invites route keeps the workspaces usable.
      api.get<UserResponse>('/users/me').then(
        (me) => {
          if (live) {
            setJoinable(me.data.data.availableWorkspaces ?? []);
            setWorkspaces({
              state: 'ready',
              items: me.data.data.Workspace ?? [],
            });
          }
        },
        () => live && setWorkspaces({ state: 'error' })
      );
      api.get<{ data?: PendingInvite[] }>('/users/invites').then(
        (res) =>
          live && setInvites({ state: 'ready', items: res.data.data ?? [] }),
        () => live && setInvites({ state: 'error' })
      );
    })().catch(() => {
      if (live) {
        setWorkspaces({ state: 'error' });
        setInvites({ state: 'error' });
      }
    });
    return () => {
      live = false;
    };
    // biome-ignore lint/correctness/useExhaustiveDependencies: attempt re-runs the load
  }, [isLoaded, isSignedIn, attempt]);

  function open(workspaceId: string) {
    setWorkspaceInStorage(workspaceId);
    // Full reload so the authenticated layout loads the new workspace.
    window.location.href = '/dashboard';
  }

  async function accept(invite: PendingInvite) {
    setBusy(invite.id);
    setFailed(null);
    try {
      await acceptInvite(await client(), invite.workspaceId, invite.id);
      // The reload in open() drops a toast, so the v3 shell shows it after load.
      setFlashToast(`You joined ${wsName(invite)}`);
      open(invite.workspaceId);
    } catch (error) {
      const full =
        hosted &&
        (error as { code?: string } | null)?.code === 'MEMBER_LIMIT_REACHED';
      setFailed({ kind: full ? 'full' : 'accept', invite });
      setBusy(null);
    }
  }

  async function isMember(workspaceId: string): Promise<boolean> {
    try {
      const me = await (await client()).get<UserResponse>('/users/me');
      return (me.data.data.Workspace ?? []).some((ws) => ws.id === workspaceId);
    } catch {
      return false;
    }
  }

  async function join(workspace: JoinableWorkspace) {
    setBusy(workspace.id);
    setFailed(null);
    const request = async () =>
      (await client()).post(`/workspaces/${workspace.id}/join`);
    try {
      // A join can work while its answer is lost. The next try is then refused: already a member.
      await request().catch(async (error) => {
        if (!(await isMember(workspace.id))) {
          throw error;
        }
      });
    } catch (error) {
      const refused = (error as { status?: number } | null)?.status === 403;
      setFailed({ kind: refused ? 'refused' : 'join', workspace });
      setBusy(null);
      return;
    }
    setFlashToast(`You joined ${workspace.name}`);
    setWorkspaceInStorage(workspace.id);
    // A Viewer cannot import or create, so Start is not for them. Full reload as in open().
    window.location.href = '/workbooks';
  }

  async function decline(invite: PendingInvite) {
    setBusy(invite.id);
    setFailed(null);
    try {
      const api = await client();
      const response = await api.post<{ ok: true; undoToken: string | null }>(
        `/workspaces/${invite.workspaceId}/invites/${invite.id}/decline`
      );
      setInvites((part) =>
        part.state === 'ready'
          ? { ...part, items: part.items.filter((i) => i.id !== invite.id) }
          : part
      );
      const undoToken = response.data.undoToken;
      toast(`Declined the ${wsName(invite)} invite`, {
        // A null token means the decline worked but Undo is not available.
        action: undoToken
          ? {
              label: 'Undo',
              onClick: () => {
                client()
                  .then((again) => again.post('/invites/undo', { undoToken }))
                  .then(
                    () => setAttempt((n) => n + 1),
                    () => toast('Could not undo. The invite stays declined.')
                  );
              },
            }
          : undefined,
      });
    } catch {
      setFailed({ kind: 'decline', invite });
    } finally {
      setBusy(null);
      setDeclining(null);
    }
  }

  const retry = (
    <Button
      type="button"
      variant="outline"
      size="sm"
      onClick={() => setAttempt((n) => n + 1)}
    >
      Try again
    </Button>
  );

  if (isLoaded && !isSignedIn) {
    return (
      <AuthFrame list title="Choose a workspace">
        <p className="text-sm">
          <a className="underline" href="/sign-in">
            Sign in
          </a>{' '}
          to choose a workspace.
        </p>
      </AuthFrame>
    );
  }

  // An answer from /users/me proves that the account exists.
  if (
    accountFailure &&
    (accountFailure !== 'temporary' || workspaces.state === 'error')
  ) {
    return (
      <AuthFrame list title="Choose a workspace">
        <AccountFailureBanner
          reason={accountFailure}
          onRetry={() => setAttempt((n) => n + 1)}
        />
      </AuthFrame>
    );
  }

  const email = user?.primaryEmailAddress?.emailAddress;
  const noWorkspaces =
    workspaces.state === 'ready' && workspaces.items.length === 0;
  const noInvites = invites.state === 'ready' && invites.items.length === 0;
  // Self-host always adds a workspace here.
  const ownHref = ownWorkspaceHref(hosted && noWorkspaces ? 0 : 1, goal);
  const ownWorkspace = (
    <Button asChild type="button" variant="outline" size="sm">
      <Link href={ownHref}>Create your own workspace</Link>
    </Button>
  );
  // Hosted hides a section with nothing in it. Self-host shows every section.
  const showInvites =
    !hosted ||
    invites.state === 'error' ||
    (invites.state === 'ready' && !noInvites);
  const nothingAtAll = noWorkspaces && noInvites && joinable.length === 0;
  const showWorkspaces = !hosted || !noWorkspaces || nothingAtAll;

  return (
    <AuthFrame
      list
      title="Choose a workspace"
      sub={
        email ? (
          <>
            Signed in as {email}.{' '}
            <SignOutButton>
              <Button type="button" variant="link" className="h-auto p-0">
                Not you?
              </Button>
            </SignOutButton>
          </>
        ) : undefined
      }
      top={
        hosted ? undefined : (
          <div className="flex justify-end">
            <NewWorkspace href={ownHref} />
          </div>
        )
      }
    >
      {failed?.kind === 'decline' || failed?.kind === 'accept' ? (
        <Banner
          title={
            failed.kind === 'decline'
              ? `Could not decline the ${wsName(failed.invite)} invite`
              : `You did not join ${wsName(failed.invite)} yet`
          }
        >
          The server did not answer. The invite is still open.
        </Banner>
      ) : null}
      {failed?.kind === 'full' ? (
        <Banner
          title={`${wsName(failed.invite)} is full`}
          action={ownWorkspace}
        >
          Ask {inviterName(failed.invite, 'the person who invited you')} to free
          a seat, or create your own workspace.
        </Banner>
      ) : null}
      {failed?.kind === 'refused' ? (
        <Banner title={`You could not join ${failed.workspace.name}`}>
          It may have no free seat. Create your own workspace, or ask an admin
          to invite you.
        </Banner>
      ) : null}
      {failed?.kind === 'join' ? (
        <Banner title={`You did not join ${failed.workspace.name} yet`}>
          The server did not answer. Try again in a moment.
        </Banner>
      ) : null}

      {showInvites ? (
        <section
          aria-labelledby="invites-waiting"
          className="flex flex-col gap-3 rounded-lg border border-border p-4"
        >
          <h2
            className="flex items-center gap-2 font-semibold text-sm"
            id="invites-waiting"
          >
            Invites waiting
            {invites.state === 'ready' && invites.items.length > 0 ? (
              <span className="rounded-full bg-muted px-2 text-xs">
                {invites.items.length}
              </span>
            ) : null}
          </h2>
          {invites.state === 'loading' ? <Rows /> : null}
          {invites.state === 'error' ? (
            <Banner title="Invites did not load" action={retry}>
              {hosted && (workspaces.state !== 'ready' || noWorkspaces)
                ? 'The server did not answer. Try again in a moment.'
                : 'The server did not answer. Your workspaces below are fine.'}
            </Banner>
          ) : null}
          {invites.state === 'ready' && invites.items.length === 0 ? (
            <p className="text-muted-foreground text-sm">
              No invites waiting. When someone adds you to a workspace, it shows
              here.
            </p>
          ) : null}
          {invites.state === 'ready'
            ? invites.items.map((invite) => (
                <div key={invite.id} className="flex items-center gap-3">
                  <Avatar name={wsName(invite)} />
                  <div className="flex grow flex-col">
                    <strong className="font-medium text-sm">
                      {wsName(invite)}
                    </strong>
                    <small className="text-muted-foreground text-xs">
                      {inviteLine(invite)}
                    </small>
                  </div>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={busy !== null}
                    onClick={() => setDeclining(invite)}
                  >
                    Decline
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    disabled={busy !== null}
                    aria-busy={busy === invite.id}
                    onClick={() => accept(invite)}
                  >
                    {busy === invite.id && !declining ? 'Joining' : 'Accept'}
                  </Button>
                </div>
              ))
            : null}
        </section>
      ) : null}

      {joinable.length > 0 ? (
        <section
          aria-labelledby="your-team"
          className="flex flex-col gap-3 rounded-lg border border-border p-4"
        >
          <div className="flex flex-col gap-1">
            <h2 className="font-semibold text-sm" id="your-team">
              Your team on TexAu
            </h2>
            <p className="text-muted-foreground text-sm">
              You join as a Viewer. You can't create or import until an owner
              changes your role.
            </p>
          </div>
          {joinable.map((workspace) => (
            <div key={workspace.id} className="flex items-center gap-3">
              <Avatar name={workspace.name} />
              <strong className="grow font-medium text-sm">
                {workspace.name}
              </strong>
              <Button
                type="button"
                variant="outline"
                size="sm"
                aria-label={`Join ${workspace.name}`}
                aria-busy={busy === workspace.id}
                disabled={busy !== null}
                onClick={() => join(workspace)}
              >
                {busy === workspace.id ? 'Joining' : 'Join'}
              </Button>
            </div>
          ))}
          <div className="flex justify-end">{ownWorkspace}</div>
        </section>
      ) : null}

      {showWorkspaces ? (
        <section
          aria-labelledby="your-workspaces"
          className="flex flex-col gap-3"
        >
          <h2 className="font-semibold text-sm" id="your-workspaces">
            Your workspaces
          </h2>
          {workspaces.state === 'loading' ? <Rows /> : null}
          {workspaces.state === 'error' ? (
            <Banner title="Workspaces did not load" action={retry}>
              The server did not answer. You are still signed in. Nothing
              changed.
            </Banner>
          ) : null}
          {noWorkspaces ? (
            <div className="flex flex-col items-start gap-2 rounded-lg border border-border p-6">
              <h3 className="font-semibold">You are not in a workspace yet</h3>
              <p className="text-muted-foreground text-sm">
                Make one for your team, or accept an invite above.
              </p>
              <NewWorkspace href={ownHref} />
            </div>
          ) : null}
          {workspaces.state === 'ready' && !noWorkspaces ? (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Workspace</TableHead>
                  <TableHead>Your role</TableHead>
                  <TableHead className="text-right">Members</TableHead>
                  <TableHead>Last opened</TableHead>
                  <TableHead>
                    <span className="sr-only">Open</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {workspaces.items.map((ws) => {
                  const isCurrent = ws.id === current;
                  return (
                    <TableRow
                      key={ws.id}
                      className="cursor-pointer"
                      onClick={() => open(ws.id)}
                    >
                      <TableCell>
                        <span className="flex items-center gap-2">
                          <Avatar name={ws.name} />
                          <span className="font-medium">{ws.name}</span>
                          {isCurrent ? (
                            <span className="rounded-full bg-success/10 px-2 text-success text-xs">
                              Current
                            </span>
                          ) : null}
                        </span>
                      </TableCell>
                      <TableCell>{ws.role ? roleWord(ws.role) : '–'}</TableCell>
                      <TableCell className="text-right tabular-nums">
                        {ws.memberCount ?? '–'}
                      </TableCell>
                      <TableCell>
                        {isCurrent
                          ? 'Now'
                          : ws.lastOpened
                            ? shortDate(ws.lastOpened)
                            : '–'}
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`Open ${ws.name}`}
                          onClick={(e) => {
                            e.stopPropagation();
                            open(ws.id);
                          }}
                        >
                          <ChevronRight className="size-4" aria-hidden="true" />
                        </Button>
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          ) : null}
        </section>
      ) : null}

      {hosted && workspaces.state !== 'loading' && !nothingAtAll ? (
        <section
          aria-labelledby="new-workspace"
          className="flex items-center justify-between gap-3"
        >
          <h2 className="font-semibold text-sm" id="new-workspace">
            New workspace
          </h2>
          <NewWorkspace href={ownHref} />
        </section>
      ) : null}

      {declining ? (
        <DeclineInviteDialog
          workspace={wsName(declining)}
          open
          busy={busy === declining.id}
          onCancel={() => setDeclining(null)}
          onConfirm={() => decline(declining)}
        />
      ) : null}
    </AuthFrame>
  );
}
