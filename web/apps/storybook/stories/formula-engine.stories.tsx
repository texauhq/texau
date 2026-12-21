import type { Meta, StoryObj } from '@storybook/react';
import { FormulaEngine } from '@repo/design-system/components/ui/formula-engine';

const meta: Meta<typeof FormulaEngine> = {
    title: 'ui/FormulaEngine',
    component: FormulaEngine,
};

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {};