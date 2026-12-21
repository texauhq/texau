import type { ReactNode } from "react";

export const pageWidth = "mx-auto w-full max-w-[1200px] px-4 md:px-8";

export function PageContainer({
  title,
  subtitle,
  actions,
  children,
}: {
  title: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
}) {
  // The v3 shell and <main> clip overflow, so the page itself is the scroll container.
  return (
    <div data-testid="page-scroll" className="min-h-0 w-full flex-1 overflow-y-auto">
      <div className={`${pageWidth} flex flex-col gap-6 pb-12 text-foreground`}>
        <div className="flex min-h-16 flex-wrap items-center justify-between gap-x-4 gap-y-3 py-4">
          <div className="flex min-w-0 flex-col gap-0.5 wrap-anywhere">
            <h1 className="font-semibold text-xl">{title}</h1>
            {subtitle ? <p className="text-muted-foreground text-sm">{subtitle}</p> : null}
          </div>
          {actions}
        </div>
        {children}
      </div>
    </div>
  );
}
