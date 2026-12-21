'use client';

import { SetupSteps } from '@/components/v3/setup/SetupSteps';
import { isHosted } from '@/lib/edition';
import { useWorkspace } from '@/hooks/useWorkspace';
import { useTablesApi } from '@/services/tablesApi';
import { useWorkbooksApi } from '@/services/workbooksApi';
import { useWorkspaceTablesApi } from '@/services/workspaceTablesApi';
import { createStarterWorkbook, resumeStarterWorkbook, starterWorkbookPath, type StarterPanel, type StarterWorkbook } from './createStarterWorkbook';
import { Button } from '@repo/design-system/components/ui/button';
import { ChevronRight, Search, Table2, Upload } from 'lucide-react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import {
  AuthFrame,
  Banner,
} from '../../../(unauthenticated)/components/AuthFrame';

const CARD =
  'flex w-full items-center gap-3 rounded-[var(--radius)] border border-border p-4 text-left hover:bg-muted disabled:opacity-60';

type Card = {
  panel?: StarterPanel;
  icon: ReactNode;
  title: string;
  desc: string;
};

const CSV_CARD: Card = {
  panel: 'csv',
  icon: <Upload className="size-5" />,
  title: 'Import a CSV',
  desc: 'Create a workbook, then choose a CSV file to import.',
};
const LEADS_CARD: Card = {
  panel: 'leads',
  icon: <Search className="size-5" />,
  title: 'Build a list',
  desc: 'Find companies or people, then enrich them.',
};
const BLANK_CARD: Card = {
  icon: <Table2 className="size-5" />,
  title: 'Blank workbook',
  desc: 'One empty table with name, email and company columns. Add the rest yourself.',
};

// Find leads runs on TexAu credits, so only hosted offers it here.
function startCards(goal: string | null): Card[] {
  if (!isHosted()) {
    return [CSV_CARD, BLANK_CARD];
  }
  return goal === 'search'
    ? [LEADS_CARD, CSV_CARD, BLANK_CARD]
    : [CSV_CARD, LEADS_CARD, BLANK_CARD];
}

function CardBody({
  icon,
  title,
  desc,
}: {
  icon: ReactNode;
  title: string;
  desc: string;
}) {
  return (
    <>
      <span aria-hidden="true" className="size-5 shrink-0">{icon}</span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="font-medium text-sm">{title}</span>
        <span className="text-muted-foreground text-sm">{desc}</span>
      </span>
      <ChevronRight aria-hidden="true" className="size-4 shrink-0" />
    </>
  );
}

export function OnboardingV3() {
  const router = useRouter();
  const params = useSearchParams();
  const existing = params.get('existing') === '1';
  const keys = params.get('keys');
  const { currentWorkspace } = useWorkspace();
  const { createWorkbook, getWorkbook } = useWorkbooksApi();
  const { createColumn, getWorkspaceTable } = useWorkspaceTablesApi();
  const { createTable } = useTablesApi();
  const [state, setState] = useState<'idle' | 'busy' | 'error'>('idle');
  const [panel, setPanel] = useState<StarterPanel>();
  const [partial, setPartial] = useState<StarterWorkbook>();
  const inFlight = useRef(false);
  const retry = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (partial) retry.current?.focus();
  }, [partial]);

  // Only an explicit click makes a workbook; visiting the page never does.
  // Every card makes the same starter workbook. Two of them then open a panel in it.
  async function start(withPanel?: StarterPanel) {
    if (inFlight.current) return;
    inFlight.current = true;
    setPanel(withPanel);
    setState('busy');

    let workbook: StarterWorkbook;
    try {
      workbook = partial
        ? await resumeStarterWorkbook({ getWorkbook, createColumn, createTable, getWorkspaceTable }, partial)
        : await createStarterWorkbook({ createWorkbook, createColumn });
    } catch {
      inFlight.current = false;
      setState('error');
      return;
    }
    if (!workbook.tableId || workbook.missing.length) {
      inFlight.current = false;
      setPartial(workbook);
      setState('idle');
      return;
    }
    router.push(starterWorkbookPath(workbook, withPanel));
  }

  const name = currentWorkspace?.name ?? 'Your workspace';

  return (
    <AuthFrame
      embedded
      title={`${name} is ready`}
      sub="Import a list or start with an empty table."
      top={<SetupSteps current="Start" existing={existing} keyStatus={keys === 'saved' || keys === 'skipped' ? keys : undefined} />}
    >
      <div className="flex flex-col gap-3">
        {state === 'error' ? (
          <Banner title="The workbook was not created">
            Could not create the workbook. Try again.
          </Banner>
        ) : null}
        {partial ? (
          <>
            <Banner title="The workbook was created">
              {partial.tableId
                ? 'Some starter columns are missing. Retry setup or open the workbook.'
                : 'The initial table is missing. Retry setup or open the workbook.'}
            </Banner>
            <div className="flex flex-wrap gap-2">
              <Button ref={retry} onClick={() => start(panel)} disabled={state === 'busy'} aria-busy={state === 'busy'}>
                {state === 'busy' ? 'Setting up workbook' : 'Retry setup'}
              </Button>
              <Button asChild variant="outline">
                <Link href={starterWorkbookPath(partial)}>Open workbook</Link>
              </Button>
            </div>
          </>
        ) : (
          startCards(params.get('goal')).map((card) => {
            const creating = state === 'busy' && panel === card.panel;
            return (
              <button
                key={card.title}
                type="button"
                className={CARD}
                disabled={state === 'busy'}
                aria-busy={creating}
                onClick={() => start(card.panel)}
              >
                <CardBody
                  icon={card.icon}
                  title={creating ? 'Creating workbook' : card.title}
                  desc={card.desc}
                />
              </button>
            );
          })
        )}
        <div className="flex justify-end text-sm">
          <Link className="underline" href="/workbooks">
            Go to your workbooks
          </Link>
        </div>
      </div>
    </AuthFrame>
  );
}
