import type { Meta, StoryObj } from '@storybook/react';
import { EnrichmentWaterfall } from '@repo/design-system/components/ui/enrichment-waterfall';

const meta: Meta<typeof EnrichmentWaterfall> = {
    title: 'ui/EnrichmentWaterfall',
    component: EnrichmentWaterfall,
};

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {};