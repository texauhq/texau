'use client';

import type { SetupRow } from '@/lib/setupStatus';
import { useV3 } from '@/providers/V3Provider';
import { Badge } from '@repo/design-system/components/ui/badge';
import { SectionHeading } from '@repo/design-system/components/ui/section-heading';
import { VersionLine } from './VersionLine';

type SetupListProps = {
  readonly rows: SetupRow[];
  readonly version?: string;
};

function sections(
  rows: SetupRow[]
): { group: SetupRow['group']; rows: SetupRow[] }[] {
  const grouped: { group: SetupRow['group']; rows: SetupRow[] }[] = [];
  for (const row of rows) {
    const last = grouped.at(-1);
    if (last && last.group === row.group) {
      last.rows.push(row);
    } else {
      grouped.push({ group: row.group, rows: [row] });
    }
  }
  return grouped;
}

export function SetupList({ rows, version }: SetupListProps) {
  const v3 = useV3();
  return (
    <div className="flex flex-col gap-6 text-foreground">
      <header className="flex flex-col gap-1">
        {v3 ? (
          <h2 className="font-semibold text-base">Server setup</h2>
        ) : (
          <h1 className="font-semibold text-xl">Server setup</h1>
        )}
        <p className="text-muted-foreground text-sm">
          Which services are on. On or off only.
        </p>
        {version ? <VersionLine version={version} /> : null}
      </header>
      {sections(rows).map((section) => (
        <section key={section.group}>
          <SectionHeading title={section.group} />
          <ul className="flex flex-col">
            {section.rows.map((row) => (
              <li
                className="flex items-start justify-between gap-4 border-border border-b py-3 last:border-b-0"
                key={row.id}
              >
                <div className="min-w-0">
                  <p className="font-medium text-sm">{row.label}</p>
                  {row.note ? (
                    <p className="mt-1 text-muted-foreground text-sm">
                      {row.note}
                    </p>
                  ) : null}
                </div>
                <Badge variant={row.on ? 'success-subtle' : 'neutral-subtle'}>
                  {row.on ? 'On' : 'Off'}
                </Badge>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}
