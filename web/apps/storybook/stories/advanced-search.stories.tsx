import type { Meta, StoryObj } from '@storybook/react';
import { AdvancedSearch } from '@repo/design-system/components/ui/advanced-search';

const meta: Meta<typeof AdvancedSearch> = {
    title: 'ui/AdvancedSearch',
    component: AdvancedSearch,
};

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {};