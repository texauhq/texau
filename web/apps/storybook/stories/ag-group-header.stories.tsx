import type { Meta, StoryObj } from '@storybook/react';
import { AGGroupHeader } from '../../../apps/app/app/(authenticated)/tables/[tableId]/components/TableTabs/components/AGGroupHeader';
import { useState } from 'react';

const meta = {
  title: 'AG Grid/AGGroupHeader',
  component: AGGroupHeader,
  tags: ['autodocs'],
  parameters: {
    layout: 'padded',
    docs: {
      description: {
        component: 'Column group header component for AG Grid. Renders as a small, clickable tag above grouped columns with expand/collapse functionality.',
      },
    },
  },
} satisfies Meta<typeof AGGroupHeader>;

export default meta;
type Story = StoryObj<typeof meta>;

// Mock AG Grid API and column group
const createMockParams = (groupName: string, isExpanded: boolean = true) => {
  let expanded = isExpanded;
  
  return {
    displayName: groupName,
    api: {
      addEventListener: () => {},
      removeEventListener: () => {},
      setColumnGroupOpened: (groupId: string, newState: boolean) => {
        expanded = newState;
        console.log(`Set column group ${groupId} opened:`, newState);
      },
    } as any,
    columnGroup: {
      getProvidedColumnGroup: () => ({
        getColGroupDef: () => ({
          headerName: groupName,
        }),
        getGroupId: () => `group-${groupName.toLowerCase().replace(/\s+/g, '-')}`,
        isExpanded: () => expanded,
      }),
    } as any,
  };
};

/**
 * Expanded group header showing all columns
 */
export const Expanded: Story = {
  args: createMockParams('Enrichment Actions', true),
};

/**
 * Collapsed group header hiding columns
 */
export const Collapsed: Story = {
  args: createMockParams('Contact Details', false),
};

/**
 * Interactive group header with toggle functionality
 */
export const Interactive: Story = {
  render: () => {
    const [isExpanded, setIsExpanded] = useState(true);
    
    const params = {
      displayName: 'Customer Data',
      api: {
        addEventListener: () => {},
        removeEventListener: () => {},
        setColumnGroupOpened: (groupId: string, newState: boolean) => {
          setIsExpanded(newState);
          console.log(`Toggled group:`, newState);
        },
      } as any,
      columnGroup: {
        getProvidedColumnGroup: () => ({
          getColGroupDef: () => ({
            headerName: 'Customer Data',
          }),
          getGroupId: () => 'group-customer-data',
          isExpanded: () => isExpanded,
        }),
      } as any,
    };

    return (
      <div className="flex flex-col gap-4">
        <div style={{ width: '200px', height: '34px', border: '1px solid #E4E7EC' }}>
          <AGGroupHeader {...params} />
        </div>
        <div className="text-sm text-muted-foreground">
          Current state: {isExpanded ? 'Expanded' : 'Collapsed'}
        </div>
      </div>
    );
  },
};

/**
 * Multiple group headers in table layout
 */
export const MultipleGroups: Story = {
  render: () => {
    const [states, setStates] = useState({
      enrichment: true,
      contact: true,
      company: false,
    });

    const createParams = (groupName: string, key: 'enrichment' | 'contact' | 'company') => ({
      displayName: groupName,
      api: {
        addEventListener: () => {},
        removeEventListener: () => {},
        setColumnGroupOpened: (groupId: string, newState: boolean) => {
          setStates(prev => ({ ...prev, [key]: newState }));
        },
      } as any,
      columnGroup: {
        getProvidedColumnGroup: () => ({
          getColGroupDef: () => ({
            headerName: groupName,
          }),
          getGroupId: () => `group-${key}`,
          isExpanded: () => states[key],
        }),
      } as any,
    });

    return (
      <div className="flex flex-col gap-3">
        <div className="text-sm font-medium">Column Groups</div>
        <div className="flex flex-col gap-2">
          <div style={{ width: '200px', height: '34px', border: '1px solid #E4E7EC' }}>
            <AGGroupHeader {...createParams('Enrichment Actions', 'enrichment')} />
          </div>
          <div style={{ width: '200px', height: '34px', border: '1px solid #E4E7EC' }}>
            <AGGroupHeader {...createParams('Contact Details', 'contact')} />
          </div>
          <div style={{ width: '200px', height: '34px', border: '1px solid #E4E7EC' }}>
            <AGGroupHeader {...createParams('Company Info', 'company')} />
          </div>
        </div>
        <div className="text-xs text-muted-foreground">
          States: Enrichment ({states.enrichment ? 'expanded' : 'collapsed'}), 
          Contact ({states.contact ? 'expanded' : 'collapsed'}), 
          Company ({states.company ? 'expanded' : 'collapsed'})
        </div>
      </div>
    );
  },
};

/**
 * Group header with long name
 */
export const LongGroupName: Story = {
  args: createMockParams('Very Long Column Group Name That Might Need Special Handling', true),
};

/**
 * Group header with short name
 */
export const ShortGroupName: Story = {
  args: createMockParams('Data', true),
};

/**
 * Design specifications display
 */
export const DesignSpecs: Story = {
  render: () => (
    <div className="flex flex-col gap-6 p-4">
      <div>
        <h3 className="font-semibold mb-2">Design Specs</h3>
        <ul className="text-sm space-y-1 text-muted-foreground">
          <li>• Height: 34px (matches column header height)</li>
          <li>• Font: 12px, medium weight</li>
          <li>• Color: Gray 700 (#374151)</li>
          <li>• Icons: 14px (CornerRightDown, ChevronsRight)</li>
          <li>• Icon color: Gray 500 (#6B7280)</li>
          <li>• Hover state: Gray 200 background on toggle button</li>
          <li>• Transition: 200ms for chevron rotation</li>
          <li>• Padding: 8px horizontal</li>
        </ul>
      </div>
      <div className="flex gap-6">
        <div>
          <div className="text-sm font-medium mb-2">Expanded</div>
          <div style={{ width: '180px', height: '34px', border: '1px solid #E4E7EC' }}>
            <AGGroupHeader {...createMockParams('Sample Group', true)} />
          </div>
        </div>
        <div>
          <div className="text-sm font-medium mb-2">Collapsed</div>
          <div style={{ width: '180px', height: '34px', border: '1px solid #E4E7EC' }}>
            <AGGroupHeader {...createMockParams('Sample Group', false)} />
          </div>
        </div>
      </div>
    </div>
  ),
};

/**
 * Table context simulation
 */
export const InTableContext: Story = {
  render: () => {
    const [isExpanded, setIsExpanded] = useState(true);
    
    const params = {
      displayName: 'Contact Information',
      api: {
        addEventListener: () => {},
        removeEventListener: () => {},
        setColumnGroupOpened: (groupId: string, newState: boolean) => {
          setIsExpanded(newState);
        },
      } as any,
      columnGroup: {
        getProvidedColumnGroup: () => ({
          getColGroupDef: () => ({
            headerName: 'Contact Information',
          }),
          getGroupId: () => 'group-contact',
          isExpanded: () => isExpanded,
        }),
      } as any,
    };

    return (
      <div className="flex flex-col gap-4">
        <div className="text-sm font-medium">Simulated Table Header</div>
        <div className="border rounded overflow-hidden">
          <div className="flex bg-white">
            <div style={{ width: '200px', height: '34px', borderRight: '1px solid #E4E7EC' }}>
              <AGGroupHeader {...params} />
            </div>
            <div style={{ width: '200px', height: '34px', borderRight: '1px solid #E4E7EC' }}>
              <div className="flex items-center h-full px-4 text-xs font-medium text-token-gray-700">
                Column 1
              </div>
            </div>
            <div style={{ width: '200px', height: '34px' }}>
              <div className="flex items-center h-full px-4 text-xs font-medium text-token-gray-700">
                Column 2
              </div>
            </div>
          </div>
        </div>
        <div className="text-xs text-muted-foreground">
          Group is {isExpanded ? 'expanded' : 'collapsed'}. Click the chevron to toggle.
        </div>
      </div>
    );
  },
};
