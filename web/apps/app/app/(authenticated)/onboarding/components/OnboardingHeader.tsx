'use client';

import React from 'react';
import { TexAuLogo } from '@repo/design-system/components/ui/TexAuLogo';
import { UserProfileMenu } from '../../components/UserProfileMenu';

export const OnboardingHeader = () => {
  return (
    <header className="relative z-20 flex items-center justify-between px-6 py-4">
      <div className="flex items-center">
        <TexAuLogo size="md" />
      </div>
      <div className="flex items-center">
        <UserProfileMenu sidebarOpen={false} />
      </div>
    </header>
  );
};

