import { isHosted } from '@/lib/edition';
import { ownWorkspaceHref } from '@/lib/ownWorkspace';
import { safeNext } from '@/lib/safeNext';

export type LandingInput = {
  workspaces: number;
  pendingInvites: number;
  next: string | null;
};

// Order from the prototype (auth.js landing): a safe next wins, then choose, home, or create.
export function landing(input: LandingInput): string {
  const next = safeNext(input.next, '');
  if (next) {
    return next;
  }
  if (input.pendingInvites > 0 || input.workspaces > 1) {
    return '/select-workspace';
  }
  if (input.workspaces === 1) {
    return '/workbooks';
  }
  // signup=1 looks for a workspace first, so a lost answer cannot make a second one.
  return isHosted() ? ownWorkspaceHref(0) : '/create-workspace';
}
