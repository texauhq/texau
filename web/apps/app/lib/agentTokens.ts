// Personal access tokens: scopes, role rules and form checks.
// These mirror services/backend (entities/models/agent_access.go and
// services/agent_access.go). The backend is the authority; this only lets the
// form explain a refusal before the request is sent.

export type AgentScope =
  | 'tables:read'
  | 'tables:write'
  | 'rows:write'
  | 'runs:execute'
  | 'tables:build';

export type WorkspaceRoleName = 'VIEWER' | 'EDITOR' | 'ADMIN' | 'OWNER';

type ScopeInfo = {
  scope: AgentScope;
  label: string;
  minRole: WorkspaceRoleName;
};

// Backend order (models.AgentScopes).
export const AGENT_SCOPES: ScopeInfo[] = [
  { scope: 'tables:read', label: 'Read tables and rows', minRole: 'VIEWER' },
  { scope: 'tables:write', label: 'Edit cells', minRole: 'EDITOR' },
  { scope: 'rows:write', label: 'Add rows', minRole: 'EDITOR' },
  { scope: 'runs:execute', label: 'Run columns', minRole: 'EDITOR' },
  {
    scope: 'tables:build',
    label: 'Build tables and columns',
    minRole: 'EDITOR',
  },
];

export const NAME_MAX = 80;
export const DAYS_MIN = 1;
export const DAYS_MAX = 90;
export const DAYS_DEFAULT = 30;
// An active token this close to its expiry is shown as "Expires soon".
export const SOON_MS = 7 * 24 * 60 * 60 * 1000;

const RANK: Record<WorkspaceRoleName, number> = {
  VIEWER: 0,
  EDITOR: 1,
  ADMIN: 2,
  OWNER: 3,
};

const ROLE_TITLE: Record<WorkspaceRoleName, string> = {
  VIEWER: 'Viewer',
  EDITOR: 'Editor',
  ADMIN: 'Admin',
  OWNER: 'Owner',
};

function rankOf(role: string | null | undefined): number | null {
  if (role && role in RANK) {
    return RANK[role as WorkspaceRoleName];
  }
  return null;
}

// Same rule as hasWorkspaceRoleOrAbove: an unknown role can grant nothing.
export function canGrant(role: string | null | undefined, scope: AgentScope) {
  const info = AGENT_SCOPES.find((item) => item.scope === scope);
  const have = rankOf(role);
  return Boolean(info && have !== null && have >= RANK[info.minRole]);
}

// Why a scope is disabled for this role, or null when it is allowed.
export function scopeDenyReason(
  role: string | null | undefined,
  scope: AgentScope
): string | null {
  if (canGrant(role, scope)) {
    return null;
  }
  const info = AGENT_SCOPES.find((item) => item.scope === scope);
  const need = info ? ROLE_TITLE[info.minRole] : 'a higher';
  const have =
    role && role in ROLE_TITLE ? ROLE_TITLE[role as WorkspaceRoleName] : null;
  return have
    ? `Needs the ${need} role or higher. Your role in this workspace is ${have}.`
    : `Needs the ${need} role or higher. Your role in this workspace is not known.`;
}

// Admins and owners can list and revoke every token in the workspace.
export function canManageWorkspaceTokens(role: string | null | undefined) {
  const have = rankOf(role);
  return have !== null && have >= RANK.ADMIN;
}

export type TokenForm = {
  name: string;
  scopes: AgentScope[];
  days: string;
};

export type TokenFormErrors = Partial<
  Record<'name' | 'scopes' | 'days', string>
>;

// Go counts runes after strings.TrimSpace; code points are the same count.
function nameLength(name: string): number {
  return [...name.trim()].length;
}

export function validateTokenForm(
  form: TokenForm,
  role: string | null | undefined
): TokenFormErrors {
  const errors: TokenFormErrors = {};
  const length = nameLength(form.name);
  if (length < 1) {
    errors.name = 'Enter a name.';
  } else if (length > NAME_MAX) {
    errors.name = `Use ${NAME_MAX} characters or fewer.`;
  }
  if (form.scopes.length === 0) {
    errors.scopes = 'Choose at least one permission.';
  } else {
    const denied = form.scopes.find((scope) => !canGrant(role, scope));
    if (denied) {
      errors.scopes = `Your role cannot grant ${denied}.`;
    }
  }
  const days = Number(form.days.trim());
  if (
    form.days.trim() === '' ||
    !Number.isInteger(days) ||
    days < DAYS_MIN ||
    days > DAYS_MAX
  ) {
    errors.days = `Enter a whole number of days from ${DAYS_MIN} to ${DAYS_MAX}.`;
  }
  return errors;
}

export type ExpiryState = 'ok' | 'soon' | 'expired';

export function expiryState(
  token: { status: string; expiresAt: string },
  now = new Date()
): ExpiryState {
  const end = new Date(token.expiresAt).getTime();
  if (
    token.status === 'expired' ||
    (Number.isFinite(end) && end <= now.getTime())
  ) {
    return 'expired';
  }
  if (Number.isFinite(end) && end - now.getTime() <= SOON_MS) {
    return 'soon';
  }
  return 'ok';
}

export type DisplayStatus = 'active' | 'revoked' | 'expired';

// The server's status, except that an active token past its expiry shows expired.
export function displayStatus(
  token: { status: string; expiresAt: string },
  now = new Date()
): DisplayStatus {
  if (token.status === 'revoked') {
    return 'revoked';
  }
  if (expiryState(token, now) === 'expired') {
    return 'expired';
  }
  return 'active';
}

// "12 Dec 2026"
export function longDate(value: string | null | undefined): string {
  if (!value) {
    return '';
  }
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) {
    return '';
  }
  return d.toLocaleDateString('en-GB', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  });
}

// "12 Dec 2026, 05:58"
export function dateTime(value: string | null | undefined): string {
  const day = longDate(value);
  if (!day || !value) {
    return '';
  }
  const d = new Date(value);
  const time = d.toLocaleTimeString('en-GB', {
    hour: '2-digit',
    minute: '2-digit',
  });
  return `${day}, ${time}`;
}
