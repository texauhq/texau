import type { Meta, StoryObj } from '@storybook/react';
import { REGEXP_ONLY_DIGITS_AND_CHARS } from 'input-otp';

import {
  InputPassword,
} from '@repo/design-system/components/ui/input-password';

/**
 * Accessible one-time password component with copy paste functionality.
 */
const meta = {
  title: 'ui/InputPassword',
  component: InputPassword,
  tags: ['autodocs'],
  argTypes: {},
  args: {
    maxLength: 6,
    pattern: REGEXP_ONLY_DIGITS_AND_CHARS,
    children: null,
  },

  render: (args) => (
    <InputPassword {...args} />
  ),
  parameters: {
    layout: 'centered',
  },
} satisfies Meta<typeof InputPassword>;

export default meta;

type Story = StoryObj<typeof meta>;

/**
 * The default form of the InputOTP field.
 */
export const Default: Story = {};

/**
 * Use multiple groups to separate the input slots.
 */
export const WithToggle: Story = {
  render: (args) => (
    <InputPassword {...args} />
  ),
};

/**
 * Use multiple groups to separate the input slots.
 */
export const WithoutToggle: Story = {
  render: (args) => (
    <InputPassword {...args} showToggle={false} />
  ),
};
