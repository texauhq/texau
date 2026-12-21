import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { fieldTypes } from '../constants';

const lastOnCloseAutoFocus = vi.hoisted(() => ({ current: undefined as ((event: Event) => void) | undefined }));

vi.mock('@repo/design-system/components/ui/dropdown-menu', () => {
  const Pass = ({ children }: { children?: ReactNode }) => <div>{children}</div>;
  const Content = ({ children, onCloseAutoFocus }: { children?: ReactNode; onCloseAutoFocus?: (event: Event) => void }) => {
    lastOnCloseAutoFocus.current = onCloseAutoFocus;
    return <div>{children}</div>;
  };
  const Item = ({ children, onClick, onSelect }: { children?: ReactNode; onClick?: () => void; onSelect?: () => void }) => (
    <button type="button" onClick={() => { onClick?.(); onSelect?.(); }}>
      {children}
    </button>
  );
  return {
    DropdownMenu: Pass,
    DropdownMenuTrigger: Pass,
    DropdownMenuContent: Content,
    DropdownMenuItem: Item,
    DropdownMenuSeparator: () => <hr />,
    DropdownMenuSub: Pass,
    DropdownMenuSubContent: Pass,
    DropdownMenuSubTrigger: Pass,
  };
});

import { FieldTypeDropdown } from '@repo/design-system/components/ui/DataTable/FieldTypeDropdown';

afterEach(() => {
  cleanup();
});

describe('FieldTypeDropdown Run and Rerun column actions', () => {
  it('triggers runColumn and rerunColumn directly on click even when credits > 0', () => {
    const onTypeChange = vi.fn();
    const onRunColumn = vi.fn();
    render(
      <FieldTypeDropdown
        type="processor"
        onTypeChange={onTypeChange}
        fieldTypes={fieldTypes}
        credits={2}
        rowCount={50}
        onRunColumn={onRunColumn}
      />
    );

    const runBtn = screen.getByRole('button', { name: 'Run column' });
    const rerunBtn = screen.getByRole('button', { name: 'Rerun column' });
    expect(runBtn).toBeTruthy();
    expect(rerunBtn).toBeTruthy();

    fireEvent.click(runBtn);
    expect(onTypeChange).toHaveBeenCalledWith('runColumn', undefined);

    fireEvent.click(rerunBtn);
    expect(onTypeChange).toHaveBeenCalledWith('rerunColumn', undefined);
    expect(onRunColumn).not.toHaveBeenCalled();
  });

  it('disables both Run column and Rerun column when disabled is true', () => {
    const disabledTypes = fieldTypes.map((ft) =>
      ft.value === 'runColumn' || ft.value === 'rerunColumn' ? { ...ft, disabled: true } : ft
    );
    render(
      <FieldTypeDropdown
        type="processor"
        onTypeChange={vi.fn()}
        fieldTypes={disabledTypes}
      />
    );

    expect((screen.getByRole('button', { name: 'Run column' }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole('button', { name: 'Rerun column' }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('prevents close autofocus from stealing focus away from RunPopover after clicking Run column', () => {
    render(
      <FieldTypeDropdown
        type="processor"
        onTypeChange={vi.fn()}
        fieldTypes={fieldTypes}
      />
    );

    // Closing without clicking an action preserves default focus restoration
    const normalClose = new Event('closeAutoFocus', { cancelable: true });
    lastOnCloseAutoFocus.current?.(normalClose);
    expect(normalClose.defaultPrevented).toBe(false);

    // Clicking Run column prevents DropdownMenu from restoring focus to the column trigger
    fireEvent.click(screen.getByRole('button', { name: 'Run column' }));
    const runClose = new Event('closeAutoFocus', { cancelable: true });
    lastOnCloseAutoFocus.current?.(runClose);
    expect(runClose.defaultPrevented).toBe(true);
  });
});
