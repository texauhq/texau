type TokenGetter = () => Promise<string | null>;

const TOKEN_GETTER_WAIT_MS = 5000;

type Waiter = {
  resolve: (value: string | null) => void;
  reject: (reason: unknown) => void;
  timer: ReturnType<typeof setTimeout>;
};

let tokenGetter: TokenGetter | null = null;
let waiters: Waiter[] = [];

export function setTokenGetter(fn: TokenGetter): void {
  tokenGetter = fn;
  const pending = waiters;
  waiters = [];
  for (const waiter of pending) {
    clearTimeout(waiter.timer);
    try {
      void fn().then(waiter.resolve, waiter.reject);
    } catch (error) {
      waiter.reject(error);
    }
  }
}

// Test isolation. A pending wait resolves null instead of hanging.
export function clearTokenGetter(): void {
  tokenGetter = null;
  const pending = waiters;
  waiters = [];
  for (const waiter of pending) {
    clearTimeout(waiter.timer);
    waiter.resolve(null);
  }
}

export function getToken(): Promise<string | null> {
  if (tokenGetter) {
    return tokenGetter();
  }

  return new Promise((resolve, reject) => {
    const waiter: Waiter = {
      resolve,
      reject,
      timer: setTimeout(() => {
        waiters = waiters.filter((item) => item !== waiter);
        resolve(null);
      }, TOKEN_GETTER_WAIT_MS),
    };
    waiters.push(waiter);
  });
}
