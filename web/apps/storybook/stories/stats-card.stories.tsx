import { StatsCard } from '@repo/design-system/components/ui/stats-card';
import type { Meta, StoryObj } from '@storybook/react';
import { CreditCard, Users, Zap } from 'lucide-react';

const meta = {
  title: 'ui/StatsCard',
  component: StatsCard,
  tags: ['autodocs'],
  argTypes: {
    variant: {
      control: 'select',
      options: ['default', 'usage', 'metric'],
    },
  },
} satisfies Meta<typeof StatsCard>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: {
    title: 'Total Users',
    used: 1234,
    total: 5000,
    icon: Users,
  },
};

export const Usage: Story = {
  args: {
    title: 'Credits',
    used: 45780,
    total: 100000,
    remaining: '54,220',
    variant: 'usage',
    icon: CreditCard,
    action: {
      text: 'Upgrade Plan',
      onClick: () => alert('Upgrade clicked'),
    },
  },
};

export const HighUsage: Story = {
  args: {
    title: 'API Calls',
    used: 89000,
    total: 100000,
    remaining: '11,000',
    variant: 'usage',
    icon: Zap,
  },
};
