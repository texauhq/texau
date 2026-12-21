'use client';

import { useWorkspace } from '@/hooks/useWorkspace';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@repo/design-system/components/ui/dropdown-menu';
import { cn } from '@repo/design-system/lib/utils';
import { Check, ChevronDown } from 'lucide-react';
import Link from 'next/link';

type WorkspaceMenuProps = {
  rail: boolean;
};

function markOf(name: string): string {
  const trimmed = name.trim();
  return trimmed ? trimmed.charAt(0).toUpperCase() : 'W';
}

export function WorkspaceMenu({ rail }: WorkspaceMenuProps) {
  const { currentWorkspace, workspaces, switchWorkspace, isSwitching } =
    useWorkspace();
  const name = currentWorkspace?.name ?? 'Workspace';

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          className={cn(
            'flex h-9 items-center gap-2 rounded-[8px] text-left hover:bg-accent',
            rail ? 'w-9 justify-center px-0' : 'w-full px-2'
          )}
          aria-haspopup="menu"
          aria-label={`Workspace: ${name}. Switch workspace`}
          title={name}
        >
          <span
            aria-hidden="true"
            className="grid size-6 shrink-0 place-items-center rounded-md bg-foreground text-xs font-medium text-background"
          >
            {markOf(name)}
          </span>
          <span
            className="v3-label min-w-0 flex-1 truncate text-sm font-medium"
            hidden={rail || undefined}
          >
            {name}
          </span>
          <span className="v3-label" hidden={rail || undefined}>
            <ChevronDown
              className="size-4 shrink-0 text-muted-foreground"
              aria-hidden="true"
            />
          </span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-60">
        <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
          Workspaces
        </DropdownMenuLabel>
        {workspaces.map((workspace) => {
          const current = workspace.id === currentWorkspace?.id;
          return (
            <DropdownMenuItem
              key={workspace.id}
              role="menuitemradio"
              aria-checked={current}
              disabled={isSwitching}
              onSelect={() => {
                if (current || isSwitching) {
                  return;
                }
                void switchWorkspace(workspace.id);
              }}
            >
              <span className="min-w-0 flex-1 truncate">{workspace.name}</span>
              {current ? <Check className="size-4" aria-hidden="true" /> : null}
            </DropdownMenuItem>
          );
        })}
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link href="/select-workspace">All workspaces and invites</Link>
        </DropdownMenuItem>
        {/* Prototype core.js:201-203: everyone can create a workspace. */}
        <DropdownMenuItem asChild>
          <Link href="/create-workspace?existing=1">Create workspace</Link>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <Link href="/settings/members">Workspace settings</Link>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
