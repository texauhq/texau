'use client';

import type { ReactNode } from 'react';
import { useFeature } from '@growthbook/growthbook-react';
import { MaintenanceScreen } from './MaintenanceScreen';

type MaintenanceGateProps = {
  children: ReactNode;
  /**
   * GrowthBook feature key.
   * Expected values:
   * - boolean "on" to enable maintenance mode
   * - optional value object: { title?: string; message?: string; statusUrl?: string }
   */
  featureKey?: string;
};

type MaintenanceFeatureValue =
  | boolean
  | {
    title?: string;
    message?: string;
    statusUrl?: string;
  }
  | null
  | undefined;

export function MaintenanceGate({ children, featureKey = 'is-maintenance' }: MaintenanceGateProps) {
  const { on, value } = useFeature(featureKey);
  const typedValue = value as MaintenanceFeatureValue;

  if (on) {
    const config = typeof typedValue === 'object' && typedValue ? typedValue : undefined;
    return (
      <MaintenanceScreen
        title={config?.title}
        message={config?.message}
        statusUrl={config?.statusUrl}
      />
    );
  }

  return children;
}

