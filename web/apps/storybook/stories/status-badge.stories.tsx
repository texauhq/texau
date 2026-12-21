import type { Meta, StoryObj } from '@storybook/react';

import { StatusBadge } from '@repo/design-system/components/StatusBadge';

/**
 * A status badge component that displays different statuses with appropriate icons and colors.
 * Perfect for showing the current state of processes, tasks, or system status.
 */
const meta = {
    title: 'Components/StatusBadge',
    component: StatusBadge,
    tags: ['autodocs'],
    argTypes: {
        status: {
            control: 'select',
            options: ['running', 'completed', 'idle', 'error', 'warning', 'processing', 'paused'],
            description: 'The status type that determines the icon and styling',
        },
        text: {
            control: 'text',
            description: 'Custom text to display instead of the default status text',
        },
        animate: {
            control: 'boolean',
            description: 'Whether to animate the icon (only applies to running and processing statuses)',
        },
        className: {
            control: 'text',
            description: 'Additional CSS classes to apply to the badge',
        },
    },
    args: {
        status: 'completed',
        text: undefined,
        animate: false,
        className: undefined,
    },
    parameters: {
        layout: 'centered',
    },
} satisfies Meta<typeof StatusBadge>;

export default meta;

type Story = StoryObj<typeof meta>;

/**
 * The default completed status badge.
 */
export const Completed: Story = {
    args: {
        status: 'completed',
    },
};

/**
 * A running status badge with animation.
 */
export const Running: Story = {
    args: {
        status: 'running',
        animate: true,
    },
};

/**
 * A processing status badge with spinning animation.
 */
export const Processing: Story = {
    args: {
        status: 'processing',
        animate: true,
    },
};

/**
 * An idle status badge.
 */
export const Idle: Story = {
    args: {
        status: 'idle',
    },
};

/**
 * An error status badge.
 */
export const Error: Story = {
    args: {
        status: 'error',
    },
};

/**
 * A warning status badge.
 */
export const Warning: Story = {
    args: {
        status: 'warning',
    },
};

/**
 * A paused status badge.
 */
export const Paused: Story = {
    args: {
        status: 'paused',
    },
};

/**
 * Custom text example - using a custom message instead of the default status text.
 */
export const CustomText: Story = {
    args: {
        status: 'completed',
        text: 'Successfully Deployed',
    },
};

/**
 * All status types displayed together for comparison.
 */
export const AllStatuses: Story = {
    render: () => (
        <div className="flex flex-wrap gap-4">
            <StatusBadge status="running" animate />
            <StatusBadge status="completed" />
            <StatusBadge status="idle" />
            <StatusBadge status="error" />
            <StatusBadge status="warning" />
            <StatusBadge status="processing" animate />
            <StatusBadge status="paused" />
        </div>
    ),
    parameters: {
        docs: {
            description: {
                story: 'All available status types displayed together for easy comparison.',
            },
        },
    },
};

/**
 * Animated statuses - showing the spinning animation for running and processing states.
 */
export const AnimatedStatuses: Story = {
    render: () => (
        <div className="flex flex-wrap gap-4">
            <StatusBadge status="running" animate />
            <StatusBadge status="processing" animate />
            <StatusBadge status="running" animate text="In Progress" />
            <StatusBadge status="processing" animate text="Loading Data" />
        </div>
    ),
    parameters: {
        docs: {
            description: {
                story: 'Status badges with animation enabled for running and processing states.',
            },
        },
    },
};

/**
 * Custom styling example with additional classes.
 */
export const CustomStyling: Story = {
    args: {
        status: 'completed',
        text: 'Custom Styled',
        className: 'shadow-lg border-2 border-token-green-300',
    },
    parameters: {
        docs: {
            description: {
                story: 'Example of applying custom styling through the className prop.',
            },
        },
    },
};
