import { isHosted } from '@/lib/edition';
import type { ReactNode } from 'react';

// Hosted only. The same text as the hosted moneyLine (ee/billing/money.ts).
export const MONEY =
  'Enrichments and AI run on TexAu credits. No provider keys needed.';

type Step = {
  provider: string;
  note: string;
  cost: string;
  state?: 'found' | 'skip';
};

function Side() {
  const hosted = isHosted();
  const steps: Step[] = [
    {
      provider: 'Provider 1',
      note: 'No match. 0.4 s',
      cost: hosted ? '0 credits' : '',
    },
    {
      provider: 'Provider 2',
      note: 'maya@example.com. 0.9 s',
      cost: hosted ? '1 TexAu credit' : '',
      state: 'found',
    },
    {
      provider: 'Provider 3',
      note: 'Runs only if 2 has no match',
      cost: 'Not run',
      state: 'skip',
    },
    {
      provider: 'Provider 4',
      note: 'Runs only if 3 has no match',
      cost: 'Not run',
      state: 'skip',
    },
  ];
  return (
    <aside
      aria-label="Example of a waterfall column, not your data"
      className="hidden items-center justify-center border-border border-l bg-muted p-8 min-[960px]:flex"
    >
      <div className="flex w-full max-w-[400px] flex-col gap-3">
        <p className="text-muted-foreground text-xs">How TexAu finds a work email</p>
        <div className="rounded-lg border border-border bg-background">
          <div className="border-border border-b px-4 py-3">
            <p className="font-medium text-sm">Work email, row 3</p>
            <p className="text-muted-foreground text-xs">
              Maya Lindqvist, Northbeam Analytics
            </p>
          </div>
          <ol aria-label="Provider order" className="px-4 py-1">
            {steps.map((s, i) => (
              <li
                key={s.provider}
                className={`grid grid-cols-[20px_1fr_auto] items-start gap-x-3 gap-y-2 border-border border-b py-2 text-sm last:border-b-0 ${s.state === 'skip' ? 'text-muted-foreground' : ''}`}
              >
                <span
                  className={`grid size-5 place-items-center rounded-full text-xs ${s.state === 'found' ? 'bg-success/10 text-success' : 'bg-muted text-muted-foreground'}`}
                >
                  {i + 1}
                </span>
                <div>
                  <p className={s.state === 'skip' ? '' : 'font-medium'}>
                    {s.provider}
                  </p>
                  <p
                    className={`text-xs ${s.state === 'skip' ? '' : 'text-muted-foreground'}`}
                  >
                    {s.note}
                  </p>
                </div>
                <span className="text-xs">{s.cost}</span>
              </li>
            ))}
          </ol>
        </div>
      </div>
    </aside>
  );
}

// auth.js banner(): a status message with an optional action.
export function Banner({
  kind = 'err',
  title,
  children,
  action,
}: {
  kind?: 'err' | 'warn' | 'ok';
  title: string;
  children?: ReactNode;
  action?: ReactNode;
}) {
  const tone = {
    err: 'border-destructive bg-destructive/10',
    warn: 'border-warning bg-warning/10',
    ok: 'border-success bg-success/10',
  }[kind];
  return (
    <div
      role={kind === 'err' ? 'alert' : 'status'}
      className={`flex items-start gap-3 rounded-[var(--radius)] border px-4 py-3 text-sm ${tone}`}
    >
      <div className="flex grow flex-col gap-1">
        <strong className="font-medium">{title}</strong>
        {children ? <p>{children}</p> : null}
      </div>
      {action}
    </div>
  );
}

type AuthFrameProps = {
  title: string;
  sub?: ReactNode;
  // The signed-in layout already owns the main landmark.
  embedded?: boolean;
  // Centred 440px column with no side panel (invite screens).
  solo?: boolean;
  // 720px column with no side panel (select-workspace).
  list?: boolean;
  // Above the title: setup steps, an avatar, a header action.
  top?: ReactNode;
  children: ReactNode;
};

// The v3 auth frame (auth.js frame()): brand and form on the left, a sample waterfall on the right.
export function AuthFrame({
  title,
  sub,
  embedded = false,
  solo = false,
  list = false,
  top,
  children,
}: AuthFrameProps) {
  const column = solo || list;
  const Content = embedded ? 'div' : 'main';
  return (
    <div
      className={`grid min-h-dvh bg-background ${column ? '' : 'min-[960px]:grid-cols-[minmax(440px,560px)_1fr]'}`}
    >
      <Content
        id={embedded ? undefined : 'main-content'}
        tabIndex={embedded ? undefined : -1}
        className={`flex flex-col items-center gap-6 px-4 py-6 sm:px-8 ${column ? '' : 'min-[960px]:items-start min-[960px]:pb-[clamp(1.5rem,8dvh,6rem)]'}`}
      >
        <a
          href="/"
          className="flex items-center gap-2 self-start font-semibold"
        >
          <img src="/texau-symbol.svg" width={24} height={23} alt="" />
          <span>TexAu</span>
        </a>
        <div
          className={`my-auto flex w-full flex-col gap-4 ${list ? 'max-w-[720px]' : solo ? 'max-w-[440px]' : 'max-w-[400px]'}`}
        >
          {top}
          <div className="flex flex-col gap-1">
            <h1 className="font-semibold text-2xl">{title}</h1>
            {sub ? (
              <div className="text-muted-foreground text-sm">{sub}</div>
            ) : null}
          </div>
          {children}
        </div>
      </Content>
      {column ? null : <Side />}
    </div>
  );
}
