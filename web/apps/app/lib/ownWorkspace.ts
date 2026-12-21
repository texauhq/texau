import type { User, Workspace } from '@/store/types';

const GOALS = ['list', 'search', 'ai', 'crm'];

/** The goal from About you, as it travels in the URL. Anything else is dropped. */
export function knownGoal(goal: string | null | undefined): string | null {
  return goal && GOALS.includes(goal) ? goal : null;
}

type Membership = Pick<Workspace, 'role'>;

export function ownedBy<T extends Membership>(workspaces: T[]): T[] {
  return workspaces.filter(
    (workspace) => workspace.role?.toUpperCase() === 'OWNER'
  );
}

const DAY_MS = 86_400_000;

/**
 * True for the workspace that sign-up made within the last day and that still has the name sign-up
 * gave it. A workspace id is a UUID version 7, which starts with the time of creation.
 */
function isFreshFromSignup({ id, name }: Workspace): boolean {
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-7/i.test(id)) {
    return false;
  }
  const age = Date.now() - Number.parseInt(id.replace('-', '').slice(0, 12), 16);
  return age < DAY_MS && /^My workspace$|'s Workspace$/.test(name);
}

/**
 * True when the user's only workspace is the one that sign-up made and nobody has used yet.
 * The backend sends lastOpened null both for a workspace that nobody opened and when it does not
 * know, so null alone proves nothing. The rename form must never open on a live workspace, which is
 * why it must also have one member, and either the account is new (isOnboarded false) or the
 * workspace is: About you sets isOnboarded before the workspace gets its name. A missing value is
 * no match.
 */
export function hasOnlyUntouchedWorkspace(
  user: Pick<User, 'isOnboarded' | 'Workspace'>
): boolean {
  const workspaces = user.Workspace ?? [];
  return (
    workspaces.length === 1 &&
    ownedBy(workspaces).length === 1 &&
    workspaces[0].lastOpened === null &&
    workspaces[0].memberCount === 1 &&
    (user.isOnboarded === false || isFreshFromSignup(workspaces[0]))
  );
}

/**
 * Where "Create your own workspace" goes. signup=1 names the workspace that sign-up makes, so it
 * is only for someone who has none. Anyone else gets the form for a new one.
 */
export function ownWorkspaceHref(
  workspaceCount: number,
  goal: string | null = null
): string {
  const href = `/create-workspace?${workspaceCount === 0 ? 'signup=1' : 'existing=1'}`;
  const known = knownGoal(goal);
  return known ? `${href}&goal=${known}` : href;
}

/**
 * The organization for a new workspace: the active one, if the user owns a workspace in it.
 * Otherwise nothing, and the backend uses or makes the user's own organization. Without this
 * check the workspace of an invited person would belong to the person who invited them.
 */
export function ownOrganizationId(
  workspaces: Workspace[],
  activeOrgId: string | null | undefined
): string | undefined {
  return ownedBy(workspaces).some(
    (workspace) => workspace.orgId === activeOrgId
  )
    ? (activeOrgId ?? undefined)
    : undefined;
}
