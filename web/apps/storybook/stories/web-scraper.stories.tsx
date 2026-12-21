import type { Meta, StoryObj } from '@storybook/react';
import { WebScraper } from '@repo/design-system/components/ui/web-scraper';

const meta: Meta<typeof WebScraper> = {
    title: 'ui/WebScraper',
    component: WebScraper,
};

export default meta;

type Story = StoryObj<typeof meta>;
export const Default: Story = {};