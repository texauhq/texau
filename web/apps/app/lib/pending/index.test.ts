import { expect, test } from 'vitest';
import {
  exportRows,
  importPlan,
  importPreview,
  previewLeads,
  pushDryRun,
  workbookCover,
} from './index';

test('previewLeads is a free limited preview', () => {
  expect(previewLeads('')).toEqual({ rows: [], charged: false, limited: true });
  const found = previewLeads('founders');
  expect(found.charged).toBe(false);
  expect(found.limited).toBe(true);
  expect(found.rows).toHaveLength(3);
});

test('importPreview maps exact headers and leaves Company unmapped', () => {
  expect(importPreview(['Name', 'Company Name', 'Company', 'Email'])).toEqual({
    columns: [
      { header: 'Name', mapsTo: 'Name' },
      { header: 'Company Name', mapsTo: 'Company Name' },
      { header: 'Company', mapsTo: null },
      { header: 'Email', mapsTo: 'Email' },
    ],
    unmapped: ['Company'],
  });
});

test('export over 1000 rows is a local job', () => {
  expect(exportRows(1001)).toEqual({
    mode: 'job',
    lead: '1,001 rows. This export runs in the background.',
    notice: 'Export file is ready.',
    href: '/notifications',
    charged: false,
  });
  expect(exportRows(10)).toEqual({
    mode: 'download',
    lead: '10 rows. This file downloads now.',
    notice: null,
    href: null,
    charged: false,
  });
});

test('import plan skips one email repeat unless every row is kept', () => {
  expect(importPlan('email')).toEqual({
    found: 4,
    added: 3,
    skipped: 1,
    unmapped: ['Company'],
  });
  expect(importPlan('keep')).toEqual({
    found: 4,
    added: 4,
    skipped: 0,
    unmapped: ['Company'],
  });
});

test('a workbook cover stays local', () => {
  expect(workbookCover('wb_mock')).toEqual({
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
  });
  expect(workbookCover('missing')).toBeNull();
});

test('push dry run stays local', () => {
  expect(pushDryRun()).toEqual({ destination: 'CRM', rows: 10, charged: false });
});
