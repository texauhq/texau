// The server's message for a failed call. A network failure (status 0) or a
// body without a message gives the fallback.
export function errorMessage(error: unknown, fallback: string): string {
  if (
    typeof error === 'object' &&
    error !== null &&
    'status' in error &&
    typeof (error as { status: unknown }).status === 'number' &&
    (error as { status: number }).status > 0 &&
    'message' in error &&
    typeof (error as { message: unknown }).message === 'string' &&
    (error as { message: string }).message.trim() !== '' &&
    // apiClient writes "HTTP 502: Bad Gateway" itself when the body has no message.
    !/^HTTP \d{3}: /.test((error as { message: string }).message)
  ) {
    return (error as { message: string }).message;
  }
  return fallback;
}
