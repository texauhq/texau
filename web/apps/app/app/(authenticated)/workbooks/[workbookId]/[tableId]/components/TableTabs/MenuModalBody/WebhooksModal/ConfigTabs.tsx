import { TextSelect, Lock } from 'lucide-react';
import {
  tabsListVariants,
  tabsTriggerVariants,
} from '@repo/design-system/components/ui/tabs';
import { cn } from '@repo/design-system/lib/utils';

export type ConfigTabType = 'field-mapping' | 'authentication' | 'transformation';

export interface ConfigTabsProps {
  activeTab: ConfigTabType;
  onTabChange: (tab: ConfigTabType) => void;
}

export const ConfigTabs = ({ activeTab, onTabChange }: ConfigTabsProps) => {
  const tabs: Array<{ id: ConfigTabType; label: string; icon: React.ReactNode }> = [
    { id: 'field-mapping', label: 'Field Mapping', icon: <TextSelect className="h-4 w-4" /> },
    { id: 'authentication', label: 'Authentication', icon: <Lock className="h-4 w-4" /> },
    // { id: 'transformation', label: 'Transformation', icon: <SlidersHorizontal className="h-4 w-4" /> },
  ];

  return (
    <div className={cn(tabsListVariants({ variant: 'underline' }), 'flex-shrink-0')}>
      {tabs.map((tab) => (
        <button
          key={tab.id}
          type="button"
          data-state={activeTab === tab.id ? 'active' : 'inactive'}
          className={cn(tabsTriggerVariants({ variant: 'underline' }), 'flex-1 gap-1.5')}
          onClick={() => onTabChange(tab.id)}
        >
          {tab.icon}
          {tab.label}
        </button>
      ))}
    </div>
  );
};
