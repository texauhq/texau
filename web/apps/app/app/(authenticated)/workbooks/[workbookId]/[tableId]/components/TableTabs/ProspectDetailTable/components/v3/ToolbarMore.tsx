'use client';

import type { Role } from '@/constants/roles';
import { useRole } from '@/hooks/useRole';
import { showBacklog } from '@/lib/backlog';
import { deleteRowsLabel } from '@/lib/runPlan';
import { Button } from '@repo/design-system/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@repo/design-system/components/ui/dropdown-menu';
import { MoreHorizontal } from 'lucide-react';
import Link from 'next/link';
import { Fragment } from 'react';


type MenuItem = {
  label: string;
  need: Role;
  run?: () => void;
  href?: string;
};

/**
 * Phone toolbar overflow (workbook.js:479-481): Filter, Views, Columns, then
 * Add column, Export visible rows and Push to CRM. The wide toolbar's other
 * actions follow so a phone loses nothing.
 */
export function ToolbarMore({
  selectedRowCount,
  workbookId,
  onFilter,
  onColumns,
  onViews,
  onAddColumn,
  onExport,
  onDeleteRows,
  onSchedule,
  onActions,
  onDeleteWorkbook,
  onEditSchedule,
  onEditWebhook,
  onExportAsTemplate,
  onHubSpotSync,
}: {
  selectedRowCount: number;
  workbookId?: string;
  onFilter?: () => void;
  onColumns?: () => void;
  onViews?: () => void;
  onAddColumn?: () => void;
  onExport?: () => void;
  onDeleteRows?: () => void;
  onSchedule?: () => void;
  onActions?: () => void;
  onDeleteWorkbook?: () => void;
  onEditSchedule?: () => void;
  onEditWebhook?: () => void;
  onExportAsTemplate?: () => void;
  onHubSpotSync?: () => void;
}) {
  const { can, deny } = useRole();

  const view: MenuItem[] = [
    { label: 'Filter', need: 'member', run: onFilter },
    { label: 'Views', need: 'member', run: onViews },
    { label: 'Columns', need: 'member', run: onColumns },
  ];
  const data: MenuItem[] = [];
  if (onAddColumn)
    data.push({ label: 'Add column', need: 'member', run: onAddColumn });
  if (onExport)
    data.push({ label: 'Export visible rows', need: 'member', run: onExport });
  if (onExportAsTemplate)
    data.push({ label: 'Export as template', need: 'member', run: onExportAsTemplate });
  // The push wizard route is backlog-gated, so the item is too.
  if (showBacklog && workbookId) {
    data.push({
      label: 'Push to CRM',
      need: 'member',
      href: `/workbooks/${workbookId}/push`,
    });
  }
  const more: MenuItem[] = [];
  if (selectedRowCount > 0) {
    more.push({
      label: deleteRowsLabel(selectedRowCount),
      need: 'member',
      run: onDeleteRows,
    });
  }
  more.push(
    { label: 'Schedule', need: 'admin', run: onSchedule },
    { label: 'Actions', need: 'member', run: onActions },
    { label: 'Edit schedule', need: 'admin', run: onEditSchedule },
    { label: 'Edit webhook', need: 'admin', run: onEditWebhook }
  );
  if (onHubSpotSync) {
    more.push({
      label: 'HubSpot Sync',
      need: 'admin',
      run: onHubSpotSync,
    });
  }
  if (onDeleteWorkbook) {
    more.push({
      label: 'Delete workbook',
      need: 'admin',
      run: onDeleteWorkbook,
    });
  }

  const choose = (item: MenuItem) => {
    if (!can(item.need)) {
      deny(item.need);
      return;
    }
    item.run?.();
  };
  const groups = [view, data, more].filter((group) => group.length > 0);

  // A selected action can open a modal sheet before the menu finishes closing.
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="icon"
          className="size-8"
          aria-label="More table tools"
        >
          <MoreHorizontal aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {groups.map((group, index) => (
          <Fragment key={group[0].label}>
            {index > 0 ? <DropdownMenuSeparator /> : null}
            {group.map((item) =>
              item.href ? (
                <DropdownMenuItem key={item.label} asChild>
                  <Link href={item.href}>{item.label}</Link>
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem
                  key={item.label}
                  onSelect={() => choose(item)}
                >
                  {item.label}
                </DropdownMenuItem>
              )
            )}
          </Fragment>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
