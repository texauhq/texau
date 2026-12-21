import type { Meta, StoryObj } from '@storybook/react';
import { AlertCircle, Check, AlertTriangle, X } from 'lucide-react';

import {
  Alert,
  AlertDescription,
  AlertTitle,
} from '@repo/design-system/components/ui/alert';

/**
 * Displays a callout for user attention.
 */
const meta = {
  title: 'ui/Alert',
  component: Alert,
  tags: ['autodocs'],
  argTypes: {
    variant: {
      options: ['default', 'destructive', 'success', 'warning', 'error'],
      control: { type: 'radio' },
    },
  },
  args: {
    variant: 'default',
  },
  render: (args) => (
    <Alert {...args}>
      <AlertTitle>Heads up!</AlertTitle>
      <AlertDescription>
        You can add components to your app using the cli.
      </AlertDescription>
    </Alert>
  ),
} satisfies Meta<typeof Alert>;

export default meta;

type Story = StoryObj<typeof meta>;
/**
 * The default form of the alert.
 */
export const Default: Story = {};

/**
 * Use the `destructive` alert to indicate a destructive action.
 */
export const Destructive: Story = {
  render: (args) => (
    <Alert {...args}>
      <AlertCircle className="h-4 w-4" />
      <AlertTitle>Error</AlertTitle>
      <AlertDescription>
        Your session has expired. Please log in again.
      </AlertDescription>
    </Alert>
  ),
  args: {
    variant: 'destructive',
  },
};

/**
 * Use the `success` alert to indicate a successful action.
 */
export const Success: Story = {
  render: (args) => (
    <Alert {...args}>
      <Check className="h-4 w-4" />
      <AlertTitle>Success</AlertTitle>
      <AlertDescription>
        Your action was completed successfully.
      </AlertDescription>
    </Alert>
  ),
  args: {
    variant: 'success',
  },
};

/**
 * Use the `warning` alert to indicate a warning.
 */
export const Warning: Story = {
  render: (args) => (
    <Alert {...args}>
      <AlertTriangle className="h-4 w-4" />
      <AlertTitle>Warning</AlertTitle>
      <AlertDescription>
        Please review this information carefully.
      </AlertDescription>
    </Alert>
  ),
  args: {
    variant: 'warning',
  },
};

/**
 * Use the `error` alert to indicate a error.
  */
export const Error: Story = {
  render: (args) => (
    <Alert {...args}>
      <X className="h-4 w-4" />
      <AlertTitle>Error</AlertTitle>
      <AlertDescription>
        Your action was completed successfully.
      </AlertDescription>
    </Alert>
  ),
  args: {
    variant: 'error',
  },
};