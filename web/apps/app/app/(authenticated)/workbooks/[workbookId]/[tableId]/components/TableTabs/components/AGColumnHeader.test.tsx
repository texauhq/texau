import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import type { TableColumn } from '@/services/types';
import { AGColumnHeader, getColumnColors } from './AGColumnHeader';
import { RunProgressContext } from '../ProspectDetailTable/components/v3/RunBar';

const flags = vi.hoisted(() => ({ v3: true }));
const columnStats = vi.hoisted(() => ({
    data: undefined as
        | undefined
        | { columns: Record<string, { empty: number; failed: number }> },
}));

vi.mock('@/providers/V3Provider', () => ({ useV3: () => flags.v3 }));
vi.mock('@/providers/CapabilitiesProvider', () => ({ useBillingEnabled: () => false }));
vi.mock('next/navigation', () => ({ useParams: () => ({ tableId: 'tbl-1' }) }));
vi.mock('@/store/api/runApi', () => ({
    useGetColumnStatsQuery: () => ({ data: columnStats.data }),
}));

const mix = (soft: string) => `color-mix(in srgb, var(--soft-${soft}) 30%, var(--card))`;
const edge = (soft: string) => `var(--soft-${soft})`;

function column(partial: Partial<TableColumn> = {}): TableColumn {
    return {
        id: 'col-1',
        type: partial.columnType ?? partial.type ?? 'text',
        name: 'Email',
        displayName: 'Email',
        description: null,
        createdAt: '',
        updatedAt: '',
        ...partial,
    } as TableColumn;
}

const rows: Array<[string, Partial<TableColumn>, string, string, string]> = [
    ['static', { columnType: 'static' }, mix('yellow'), edge('yellow'), 'var(--foreground)'],
    ['datasource', { columnType: 'datasource' }, mix('pink'), edge('pink'), 'var(--foreground)'],
    ['processor', { columnType: 'processor' }, mix('blue'), edge('blue'), 'var(--foreground)'],
    ['waterfall', { waterfallGroupId: 'g1' }, mix('blue'), edge('blue'), 'var(--foreground)'],
    ['processor with promptId', { columnType: 'processor', promptId: 'prompt-1' }, mix('lavender'), edge('lavender'), 'var(--foreground)'],
    ['derived', { columnType: 'derived' }, mix('mint'), edge('mint'), 'var(--foreground)'],
    ['out', { columnType: 'out' }, mix('lavender'), edge('lavender'), 'var(--foreground)'],
    ['response_data', { columnType: 'response_data' }, 'var(--muted)', 'var(--border)', 'var(--muted-foreground)'],
    ['unknown', { columnType: 'not-a-type' }, 'var(--muted)', 'var(--border)', 'var(--muted-foreground)'],
];

it.each(rows)('getColumnColors returns the 30% mix for each column type (%s)', (_label, partial, headerBg, headerBorder, textColor) => {
    const colors = getColumnColors(column(partial));
    expect(colors.headerBg).toBe(headerBg);
    expect(colors.headerBorder).toBe(headerBorder);
    expect(colors.textColor).toBe(textColor);
});

afterEach(() => {
    cleanup();
    flags.v3 = true;
    columnStats.data = undefined;
});

/** jsdom discards var() inside border-*, so the rendered border colour is read from the style React passed. */
function reactBorderRight(node: HTMLElement): string {
    const key = Object.keys(node).find((name) => name.startsWith('__reactProps$'));
    const props = key ? Reflect.get(node, key) : undefined;
    const style = props && typeof props === 'object' && 'style' in props ? props.style : undefined;
    const borderRight = style && typeof style === 'object' && style !== null && 'borderRight' in style
        ? Reflect.get(style, 'borderRight')
        : '';
    return typeof borderRight === 'string' ? borderRight : '';
}

function renderHeader(
    partial: Partial<TableColumn> = {},
    isSelected = false,
    extra: { isPolling?: boolean; rowCount?: number; fillRowCount?: number } = {},
) {
    const view = render(
        <AGColumnHeader
            column={column({ columnType: 'static', dataType: 'text', ...partial })}
            fieldTypes={[]}
            onTypeChange={() => {}}
            onModalOpen={() => {}}
            isSelected={isSelected}
            isPolling={extra.isPolling}
            rowCount={extra.rowCount}
            fillRowCount={extra.fillRowCount}
        />
    );
    return { ...view, header: view.container.firstElementChild as HTMLElement };
}

it('the v3 flag does not force the neutral header', () => {
    flags.v3 = true;
    const { header } = renderHeader({ columnType: 'static' });
    expect(header.style.backgroundColor).toBe(mix('yellow'));
    expect(reactBorderRight(header)).toContain('var(--soft-yellow)');
});

it('a selected header keeps the tinted icon tile', () => {
    const { container, header } = renderHeader({ columnType: 'static', dataType: 'text' }, true);
    const tile = container.querySelector('span[title]') as HTMLElement;
    expect(tile.className).toContain('bg-soft-yellow/60');
    expect(tile.className).toContain('size-5');
    expect(tile.className).toContain('rounded-[6px]');
    expect(header.style.backgroundColor).toBe(mix('yellow'));
    expect(header.style.boxShadow).toBe('inset 0 0 0 2px var(--ring)');
});

it('the header bar is 3px with a primary fill while the column runs', () => {
    columnStats.data = { columns: { 'col-1': { empty: 40, failed: 10 } } };
    const { container } = renderHeader(
        { columnType: 'processor', processorConfig: {} },
        false,
        { isPolling: true, rowCount: 100 },
    );
    const bar = container.querySelector('[data-testid="fill-bar"]');
    expect(bar?.className).toContain('h-[3px]');
    expect(bar?.className).toContain('bg-primary');
    expect(bar?.querySelector('.bg-success')).toBeNull();
    expect(bar?.querySelector('.bg-destructive')).toBeNull();
});

it('the header bar keeps the green and red split when finished', () => {
    columnStats.data = { columns: { 'col-1': { empty: 40, failed: 10 } } };
    const { container } = renderHeader(
        { columnType: 'processor', processorConfig: {} },
        false,
        { rowCount: 100 },
    );
    const bar = container.querySelector('[data-testid="fill-bar"]');
    expect(bar?.className).toContain('h-[3px]');
    expect(bar?.className).not.toContain('bg-primary');
    expect(bar?.querySelector('.bg-success')).toBeTruthy();
    expect(bar?.querySelector('.bg-destructive')).toBeTruthy();
});

it('shows per-column done/total badge and determinate progress bar from RunProgressContext', () => {
    const { container } = render(
        <RunProgressContext.Provider
            value={{
                columns: [{ columnId: 'col-1', jobId: 'j1', name: 'Email', done: 3, total: 10 }],
                names: { 'col-1': 'Email' },
                jobs: { status: 'success', columnIds: ['col-1'] },
                onStop: () => {},
            }}
        >
            <AGColumnHeader
                column={column({ id: 'col-1', columnType: 'processor', processorConfig: {} })}
                fieldTypes={[]}
                onTypeChange={() => {}}
                onModalOpen={() => {}}
                rowCount={10}
            />
        </RunProgressContext.Provider>
    );
    const badge = container.querySelector('[data-testid="column-run-progress"]');
    expect(badge?.textContent).toBe('3/10');
    const bar = container.querySelector('[data-testid="fill-bar"]');
    expect(bar?.querySelector('div')?.getAttribute('style')).toContain('width: 30%');
});

it('does not show live progress badge on non-running columns', () => {
    const { container } = render(
        <RunProgressContext.Provider
            value={{
                columns: [{ columnId: 'col-other', jobId: 'j1', name: 'Other', done: 3, total: 10 }],
                names: { 'col-other': 'Other' },
                jobs: { status: 'success', columnIds: ['col-other'] },
                onStop: () => {},
            }}
        >
            <AGColumnHeader
                column={column({ id: 'col-1', columnType: 'processor', processorConfig: {} })}
                fieldTypes={[]}
                onTypeChange={() => {}}
                onModalOpen={() => {}}
                rowCount={10}
            />
        </RunProgressContext.Provider>
    );
    expect(container.querySelector('[data-testid="column-run-progress"]')).toBeNull();
});

it('preserves a rename draft when AG Grid restores focus to its header wrapper', async () => {
    const onRename = vi.fn();
    const { getByTitle } = render(
        <div className="ag-header-cell" tabIndex={-1} data-testid="grid-header">
            <AGColumnHeader
                column={column({ columnType: 'static', dataType: 'text' })}
                fieldTypes={[]}
                onTypeChange={() => {}}
                onModalOpen={() => {}}
                onRename={onRename}
            />
        </div>,
    );
    fireEvent.doubleClick(getByTitle('Double-click to rename'));
    const input = screen.getByRole('textbox') as HTMLInputElement;
    fireEvent.change(input, { target: { value: 'Company' } });
    await act(async () => { screen.getByTestId('grid-header').focus(); });
    expect(screen.getByRole('textbox')).toBe(input);
    expect(document.activeElement).toBe(input);
    expect(input.value).toBe('Company');
    expect(onRename).not.toHaveBeenCalled();

    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onRename).toHaveBeenCalledExactlyOnceWith('col-1', 'Company');
});
