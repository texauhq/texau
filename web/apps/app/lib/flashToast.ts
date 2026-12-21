// A toast that survives one full page reload. The sender stores it, and the v3
// shell shows it once after the next load.
const KEY = 'v3_flash_toast';

export function setFlashToast(message: string): void {
  try {
    sessionStorage.setItem(KEY, message);
  } catch {
    // Storage blocked: the toast is lost, the reload still happens.
  }
}

export function takeFlashToast(): string | null {
  try {
    const message = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    return message;
  } catch {
    return null;
  }
}
