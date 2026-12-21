import { EmptyState } from '@repo/design-system/components/ui/empty-state';
import type { Meta, StoryObj } from '@storybook/react';
import { Database, FileText, Plus } from 'lucide-react';

const meta = {
  title: 'ui/EmptyState',
  component: EmptyState,
  tags: ['autodocs'],
} satisfies Meta<typeof EmptyState>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: {
    icon: Database,
    title: 'No tables yet',
    description: 'Create your first table to start enriching data',
    action: {
      label: 'Create Table',
      icon: Plus,
      onClick: () => alert('Create table'),
    },
  },
};

export const WithSecondaryAction: Story = {
  args: {
    icon: FileText,
    title: 'No templates found',
    description: 'Get started by creating a template or import from library',
    action: {
      label: 'Create Template',
      icon: Plus,
      onClick: () => {},
    },
    secondaryAction: {
      label: 'Browse Library',
      onClick: () => {},
    },
  },
};
