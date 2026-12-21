import { TriangleAlert } from 'lucide-react';

export function NoReferenceWarning({ ids }: { ids: string[] }) {
  if (ids.length > 0) return null;
  return (
    <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
      <TriangleAlert className="h-3.5 w-3.5" />
      This column doesn&apos;t reference any other columns, so it will never run
      automatically.
    </p>
  );
}
