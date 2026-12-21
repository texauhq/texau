import type { Meta, StoryObj } from '@storybook/react';
import { DomainLogo } from '@repo/design-system/components/ui/domain-logo';

const meta = {
  title: 'ui/DomainLogo',
  component: DomainLogo,
  tags: ['autodocs'],
  argTypes: {
    domain: {
      control: 'text',
      description: 'The domain to fetch the logo for',
    },
    size: {
      control: 'number',
      description: 'Size of the logo in pixels',
    },
  },
  parameters: {
    layout: 'centered',
  },
} satisfies Meta<typeof DomainLogo>;

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * Default domain logo at 16px (typical table cell size)
 */
export const Default: Story = {
  args: {
    domain: 'google.com',
    size: 16,
  },
};

/**
 * Larger logo for prominent display
 */
export const Large: Story = {
  args: {
    domain: 'github.com',
    size: 32,
  },
};

/**
 * Medium logo
 */
export const Medium: Story = {
  args: {
    domain: 'microsoft.com',
    size: 24,
  },
};

/**
 * Small logo for compact displays
 */
export const Small: Story = {
  args: {
    domain: 'apple.com',
    size: 12,
  },
};

/**
 * Multiple logos displayed together (typical table scenario)
 */
export const MultipleLogos: Story = {
  render: () => (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-3">
        <DomainLogo domain="google.com" size={16} />
        <span className="text-sm">google.com</span>
      </div>
      <div className="flex items-center gap-3">
        <DomainLogo domain="github.com" size={16} />
        <span className="text-sm">github.com</span>
      </div>
      <div className="flex items-center gap-3">
        <DomainLogo domain="microsoft.com" size={16} />
        <span className="text-sm">microsoft.com</span>
      </div>
      <div className="flex items-center gap-3">
        <DomainLogo domain="apple.com" size={16} />
        <span className="text-sm">apple.com</span>
      </div>
      <div className="flex items-center gap-3">
        <DomainLogo domain="amazon.com" size={16} />
        <span className="text-sm">amazon.com</span>
      </div>
    </div>
  ),
};

/**
 * Table cell simulation showing logo with URL text
 */
export const InTableCell: Story = {
  render: () => (
    <div className="border rounded p-2 w-64">
      <div className="flex items-center gap-2">
        <DomainLogo domain="linkedin.com" size={16} />
        <span className="text-sm truncate">https://www.linkedin.com/company/example</span>
      </div>
    </div>
  ),
};

/**
 * Graceful fallback for invalid/unavailable logos
 */
export const InvalidDomain: Story = {
  args: {
    domain: 'this-domain-does-not-exist-12345.com',
    size: 16,
  },
};
