import type { Meta, StoryObj } from '@storybook/react';
import { TemplateLibrary } from '@repo/design-system/components/ui/template-library';

const meta: Meta<typeof TemplateLibrary> = {
    title: 'ui/TemplateLibrary',
    component: TemplateLibrary,
};

export default meta;

type Story = StoryObj<typeof meta>;
export const Default: Story = {};