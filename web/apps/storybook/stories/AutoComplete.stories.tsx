import type { Meta, StoryObj } from '@storybook/react';
import { AutoComplete, type ColumnOption } from '@repo/design-system/components/ui/AutoComplete';

const meta: Meta<typeof AutoComplete> = {
    title: 'UI/AutoComplete',
    component: AutoComplete,
    parameters: {
        layout: 'centered',
    },
    tags: ['autodocs'],
    argTypes: {
        placeholder: {
            control: 'text',
            description: 'Placeholder text for the input field',
        },
        value: {
            control: 'text',
            description: 'Current selected value',
        },
        onChange: {
            action: 'changed',
            description: 'Callback function when value changes',
        },
        disabled: {
            control: 'boolean',
            description: 'Whether the dropdown is disabled',
        },
        freeSolo: {
            control: 'boolean',
            description: 'Allow users to enter custom values not in the options list',
        },
        className: {
            control: 'text',
            description: 'Additional CSS classes',
        },
    },
};

export default meta;
type Story = StoryObj<typeof meta>;

// Mock data for stories
const mockOptions: ColumnOption[] = [
    { id: 'name', name: 'Name', type: 'text' },
    { id: 'email', name: 'Email', type: 'email' },
    { id: 'company_name', name: 'Company Name', type: 'text' },
    { id: 'website', name: 'Website', type: 'url' },
    { id: 'phone', name: 'Phone', type: 'phone' },
    { id: 'role', name: 'Role', type: 'text' },
    { id: 'industry', name: 'Industry', type: 'text' },
    { id: 'location', name: 'Location', type: 'text' },
    { id: 'linkedin', name: 'LinkedIn', type: 'url' },
    { id: 'twitter', name: 'Twitter', type: 'url' },
    { id: 'domain', name: 'Domain', type: 'text' },
    { id: 'revenue', name: 'Revenue', type: 'number' },
];

// Default story
export const Default: Story = {
    args: {
        placeholder: 'Select or type a column name',
        value: '',
        options: mockOptions,
        disabled: false,
    },
};

// With pre-selected value
export const WithSelectedValue: Story = {
    args: {
        placeholder: 'Select or type a column name',
        value: 'email',
        options: mockOptions,
        disabled: false,
    },
};

// Disabled state
export const Disabled: Story = {
    args: {
        placeholder: 'Select or type a column name',
        value: 'name',
        options: mockOptions,
        disabled: true,
    },
};

// Empty options
export const EmptyOptions: Story = {
    args: {
        placeholder: 'Select or type a column name',
        value: '',
        options: [],
        disabled: false,
    },
};

// Limited options
export const LimitedOptions: Story = {
    args: {
        placeholder: 'Select or type a column name',
        value: '',
        options: mockOptions.slice(0, 3),
        disabled: false,
    },
};

// With custom styling
export const CustomStyling: Story = {
    args: {
        placeholder: 'Select or type a column name',
        value: '',
        options: mockOptions,
        disabled: false,
        className: 'w-80',
    },
};

// Free Solo enabled (default)
export const FreeSoloEnabled: Story = {
    args: {
        placeholder: 'Type to search or add custom value...',
        value: '',
        options: mockOptions,
        disabled: false,
        freeSolo: true,
    },
    parameters: {
        docs: {
            description: {
                story: 'Free solo mode allows users to type custom values. Try typing something not in the list to see the "Add custom value" option.',
            },
        },
    },
};

// Free Solo disabled
export const FreeSoloDisabled: Story = {
    args: {
        placeholder: 'Select from available options only',
        value: '',
        options: mockOptions,
        disabled: false,
        freeSolo: false,
    },
    parameters: {
        docs: {
            description: {
                story: 'When free solo is disabled, users can only select from predefined options.',
            },
        },
    },
};

// Interactive example
export const Interactive: Story = {
    args: {
        placeholder: 'Try typing to search or add custom values...',
        value: '',
        options: mockOptions,
        disabled: false,
        freeSolo: true,
    },
    parameters: {
        docs: {
            description: {
                story: 'Try typing in the input field to search through options, or type something not in the list to add a custom value.',
            },
        },
    },
};
