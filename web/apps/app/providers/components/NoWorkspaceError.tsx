'use client';

import React from 'react';
import { SignOutButton } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { AlertCircle, Mail } from 'lucide-react';
import { TexAuLogo } from '@repo/design-system/components/ui/TexAuLogo';
import { supportEmail } from '@/lib/publicUrls';

/**
 * NoWorkspaceError - Component displayed when user has no workspace and no available workspaces
 * 
 * This component is shown when:
 * - User has no active workspace (Workspace: [])
 * - User has no available workspaces to join (availableWorkspaces: [])
 * 
 * Provides options to contact support or sign out.
 */
export const NoWorkspaceError: React.FC = () => {
  const email = supportEmail();
  return (
    <div className="fixed inset-0 flex flex-col items-center justify-center bg-gradient-to-br from-destructive/10 via-background to-destructive/10 z-50">
      <div className="bg-card shadow-lg rounded-2xl p-8 flex flex-col items-center gap-6 border border-destructive/10 animate-fade-in max-w-md mx-4">
        {/* Logo */}
        <div className="flex justify-center">
          <TexAuLogo size="md" />
        </div>

        {/* Error Icon */}
        <div className="relative">
          <AlertCircle className="h-16 w-16 text-destructive" />
        </div>

        {/* Error Message */}
        <div className="flex flex-col items-center gap-2 text-center">
          <h2 className="text-xl font-semibold text-foreground">No Workspace Available</h2>
          <p className="text-sm text-muted-foreground">
            You don't have access to any workspace.
            {email
              ? ' Please contact support to get access to a workspace or create a new one.'
              : null}
          </p>
        </div>

        {/* Action Buttons */}
        <div className="flex flex-col gap-3 w-full">
          {email ? (
            <a
              href={`mailto:${email}`}
              className="w-full"
            >
              <Button className="w-full" variant="default">
                <Mail className="w-4 h-4 mr-2" />
                Contact Support
              </Button>
            </a>
          ) : null}
          <SignOutButton redirectUrl="/sign-in">
            <Button variant="outline" className="w-full">
              Sign Out
            </Button>
          </SignOutButton>
        </div>
      </div>
    </div>
  );
};
