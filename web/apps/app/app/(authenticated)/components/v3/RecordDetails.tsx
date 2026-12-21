import type { ComponentProps } from 'react';

export function RecordDetails({ children, onClick, className = 'lg:hidden' }: Pick<ComponentProps<'details'>, 'children' | 'onClick' | 'className'>) {
  return (
    <details className={`mt-1 text-xs text-muted-foreground ${className}`} onClick={onClick}>
      <summary className="cursor-pointer focus-visible:outline-ring">More information</summary>
      <div className="mt-1 space-y-0.5">{children}</div>
    </details>
  );
}
