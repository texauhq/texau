import type { Meta, StoryObj } from '@storybook/react';
import { UsageDashboard } from '@repo/design-system/components/ui/usage-dashboard';

const meta: Meta<typeof UsageDashboard> = {
    title: 'ui/UsageDashboard',
    component: UsageDashboard,
};

export default meta;

type Story = StoryObj<typeof meta>;
export const Default: Story = {};