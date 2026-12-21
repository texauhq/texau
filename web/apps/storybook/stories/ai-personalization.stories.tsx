import type { Meta, StoryObj } from '@storybook/react';
import { AIPersonalization } from '@repo/design-system/components/ui/ai-personalization';

const meta: Meta<typeof AIPersonalization> = {
    title: 'ui/AIPersonalization',
    component: AIPersonalization,
};

export default meta;

type Story = StoryObj<typeof meta>;
export const Default: Story = {};