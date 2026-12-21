import type { Meta, StoryObj } from '@storybook/react';
import { CellStatusBadge } from '@repo/design-system/components/ui/cell-status-badge';

const meta = {
  title: 'ui/CellStatusBadge',
  component: CellStatusBadge,
  tags: ['autodocs'],
  argTypes: {
    status: {
      control: 'select',
      options: ['processing', 'failed', 'pending', 'condition_not_met', 'skipped', 'not_found'],
      description: 'The status type to display',
    },
    mode: {
      control: 'select',
      options: ['badge', 'text'],
      description: 'Display mode: badge or text-only',
    },
  },
  parameters: {
    layout: 'centered',
  },
} satisfies Meta<typeof CellStatusBadge>;

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * Processing status indicates the cell is currently being executed.
 * Uses blue color scheme.
 */
export const Processing: Story = {
  args: {
    status: 'processing',
    mode: 'text',
  },
};

/**
 * Failed status indicates the cell execution encountered an error.
 * Uses red/destructive color scheme.
 */
export const Failed: Story = {
  args: {
    status: 'failed',
    mode: 'text',
  },
};

/**
 * Pending status indicates the cell is queued for execution.
 * Uses yellow/warning color scheme.
 */
export const Pending: Story = {
  args: {
    status: 'pending',
    mode: 'text',
  },
};

/**
 * Condition Not Met status indicates conditional logic was not satisfied.
 * Uses gray/secondary color scheme.
 */
export const ConditionNotMet: Story = {
  args: {
    status: 'condition_not_met',
    mode: 'text',
  },
};

/**
 * Skipped status indicates the cell execution was intentionally skipped.
 * Uses gray/secondary color scheme.
 */
export const Skipped: Story = {
  args: {
    status: 'skipped',
    mode: 'text',
  },
};

/**
 * Not Found status indicates required data was not found.
 * Uses orange/warning color scheme.
 */
export const NotFound: Story = {
  args: {
    status: 'not_found',
    mode: 'text',
  },
};

/**
 * Badge mode displays the status as a full badge with background color.
 * Suitable for more prominent status display.
 */
export const ProcessingBadge: Story = {
  args: {
    status: 'processing',
    mode: 'badge',
  },
};

/**
 * Badge mode for failed status.
 */
export const FailedBadge: Story = {
  args: {
    status: 'failed',
    mode: 'badge',
  },
};

/**
 * Badge mode for pending status.
 */
export const PendingBadge: Story = {
  args: {
    status: 'pending',
    mode: 'badge',
  },
};

/**
 * All statuses displayed in text mode for comparison.
 */
export const AllStatusesText: Story = {
  render: () => (
    <div className="flex flex-col gap-3">
      <CellStatusBadge status="processing" mode="text" />
      <CellStatusBadge status="failed" mode="text" />
      <CellStatusBadge status="pending" mode="text" />
      <CellStatusBadge status="condition_not_met" mode="text" />
      <CellStatusBadge status="skipped" mode="text" />
      <CellStatusBadge status="not_found" mode="text" />
    </div>
  ),
};

/**
 * All statuses displayed in badge mode for comparison.
 */
export const AllStatusesBadge: Story = {
  render: () => (
    <div className="flex flex-col gap-3">
      <CellStatusBadge status="processing" mode="badge" />
      <CellStatusBadge status="failed" mode="badge" />
      <CellStatusBadge status="pending" mode="badge" />
      <CellStatusBadge status="condition_not_met" mode="badge" />
      <CellStatusBadge status="skipped" mode="badge" />
      <CellStatusBadge status="not_found" mode="badge" />
    </div>
  ),
};
