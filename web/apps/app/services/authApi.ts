import { useApiClient } from '@/hooks/useApiClient';

/** Error codes POST /auth/change-password sends in its error body. */
export type ChangePasswordErrorCode = 'INVALID_CREDENTIALS' | 'VALIDATION_FAILED';

/** Result of a password change. `sessionReplaced` means the session cookie now holds a new token. */
export interface ChangePasswordResult {
  ok: true;
  sessionReplaced: boolean;
}

/** Body of POST /admin/users/:userId/reset-password. */
export interface AdminResetPasswordResponse {
  message: string;
  data: { userId: string; method: string };
}

/** Local-auth account calls: change the signed-in user's password, or reset another user's. */
export const useAuthApi = () => {
  const { apiClient, isAuthReady } = useApiClient();

  /**
   * Goes through the app's own route, which holds the session cookie. It swaps
   * in the new token when the backend returns one (`sessionReplaced`).
   */
  const changePassword = async (input: {
    currentPassword: string;
    newPassword: string;
  }): Promise<ChangePasswordResult> => {
    const response = await fetch('/api/auth/change-password', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(input),
    });
    const body: unknown = await response.json().catch(() => null);
    const fields =
      body && typeof body === 'object' && !Array.isArray(body)
        ? (body as Record<string, unknown>)
        : {};
    if (!response.ok) {
      throw {
        status: response.status,
        ...(typeof fields.code === 'string' ? { code: fields.code } : {}),
      };
    }
    return { ok: true, sessionReplaced: fields.sessionReplaced === true };
  };

  /** Sets `password` when given. Without one the server emails a reset link. */
  const adminResetPassword = async (
    userId: string,
    password?: string
  ): Promise<AdminResetPasswordResponse> =>
    (
      await apiClient.post<AdminResetPasswordResponse>(
        `/admin/users/${encodeURIComponent(userId)}/reset-password`,
        password ? { password } : undefined,
        { skipToast: true }
      )
    ).data;

  return { changePassword, adminResetPassword, isAuthReady };
};
