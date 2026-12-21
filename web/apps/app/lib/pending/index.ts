export type LeadRow = { name: string; company: string; title: string };

export type ImportColumn = { header: string; mapsTo: string | null };

const EXACT_FIELDS = ['Name', 'Email', 'Company Name'] as const;

export function previewLeads(query: string): { rows: LeadRow[]; charged: false; limited: true } {
  if (query.trim() === '') {
    return { rows: [], charged: false, limited: true };
  }
  return {
    charged: false,
    limited: true,
    rows: [
      { name: 'Avery Chen', company: 'Acme', title: 'Founder' },
      { name: 'Sam Ortiz', company: 'Northwind', title: 'Founder' },
      { name: 'Riley Shah', company: 'Initech', title: 'Founder' },
    ],
  };
}

export type ImportPlan = {
  found: number;
  added: number;
  skipped: number;
  unmapped: string[];
};

export type ExportPlan = {
  mode: 'download' | 'job';
  lead: string;
  notice: string | null;
  href: string | null;
  charged: false;
};

function groupedCount(rowCount: number): string {
  return String(rowCount).replace(/\B(?=(\d{3})+(?!\d))/g, ',');
}

export function exportRows(rowCount: number): ExportPlan {
  const count = groupedCount(rowCount);
  if (rowCount > 1000) {
    return {
      mode: 'job',
      lead: `${count} rows. This export runs in the background.`,
      notice: 'Export file is ready.',
      href: '/notifications',
      charged: false,
    };
  }
  return {
    mode: 'download',
    lead: `${count} rows. This file downloads now.`,
    notice: null,
    href: null,
    charged: false,
  };
}

export function importPlan(dedupe: 'email' | 'keep'): ImportPlan {
  if (dedupe === 'keep') {
    return { found: 4, added: 4, skipped: 0, unmapped: ['Company'] };
  }
  return { found: 4, added: 3, skipped: 1, unmapped: ['Company'] };
}

export function importPreview(headers: string[]): { columns: ImportColumn[]; unmapped: string[] } {
  const columns = headers.map((header) => ({
    header,
    mapsTo: EXACT_FIELDS.includes(header as (typeof EXACT_FIELDS)[number]) ? header : null,
  }));
  return {
    columns,
    unmapped: columns.filter((column) => column.mapsTo === null).map((column) => column.header),
  };
}

export function pushDryRun(): { destination: string; rows: number; charged: false } {
  return { destination: 'CRM', rows: 10, charged: false };
}

export type WorkbookRun = {
  id: string;
  column: string;
  status: 'Done' | 'Failed';
  summary: string;
};

export function workbookCover(workbookId: string): {
  name: string;
  tableId: string;
  runs: WorkbookRun[];
} | null {
  if (workbookId === 'missing') {
    return null;
  }
  return {
    name: 'Untitled workbook',
    tableId: 'tbl_mock',
    runs: [
      {
        id: 'run_1',
        column: 'Email',
        status: 'Done',
        summary: 'Lookup wrote Email.',
      },
    ],
  };
}
