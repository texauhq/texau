import type { Meta, StoryObj } from '@storybook/react';
import { TeamManagement } from '@repo/design-system/components/ui/team-management';

const meta: Meta<typeof TeamManagement> = {
    title: 'ui/TeamManagement',
    component: TeamManagement,
};

export default meta;

type Story = StoryObj<typeof meta>;
export const Default: Story = {};