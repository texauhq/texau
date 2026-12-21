/** Shown when the backend is busy with another checkout or plan change of the organization. */
export const BILLING_LOCK_BUSY_MESSAGE = 'Another plan change for this workspace is in progress. Try again in a minute.';

// The backend answers 409 with one of these when another checkout or plan change of the
// organization holds its billing lock (withOrgBillingLock in billing_checkout_guard_ee.go).
const LOCK_BUSY = /another (checkout is being opened|billing change is in progress)/i;

/** Whether a failed request was refused because another billing change is running. */
export function isBillingLockBusy(status: number, message: string | undefined): boolean {
  return status === 409 && LOCK_BUSY.test(message ?? '');
}
