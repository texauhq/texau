// The admin reset route only accepts platform admins, and only local sign-in
// has passwords for us to reset. A missing flag counts as not an admin.
export function canResetPasswords(input: {
  canManageMembers: boolean;
  isPlatformAdmin: boolean | undefined;
  localAuth: boolean;
}): boolean {
  return (
    input.canManageMembers && input.isPlatformAdmin === true && input.localAuth
  );
}
