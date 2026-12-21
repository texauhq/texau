import type { Meta, StoryObj } from '@storybook/react';
import { WorkflowBuilder } from '@repo/design-system/components/ui/workflow-builder';

const meta: Meta<typeof WorkflowBuilder> = {
    title: 'ui/WorkflowBuilder',
    component: WorkflowBuilder,
};

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {};