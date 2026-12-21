import type { Meta, StoryObj } from '@storybook/react';
import { IntegrationsManager } from '@repo/design-system/components/ui/integrations-management';

const meta: Meta<typeof IntegrationsManager> = {
    title: 'ui/IntegrationsManager',
    component: IntegrationsManager,
};

export default meta;

type Story = StoryObj<typeof meta>;
export const Default: Story = {};