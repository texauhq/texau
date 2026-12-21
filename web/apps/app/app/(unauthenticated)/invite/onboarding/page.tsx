'use client';

import { useAuth } from '@repo/auth/client';
import { Button } from '@repo/design-system/components/ui/button';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import { cn } from '@repo/design-system/lib/utils';
import { Loader2 } from 'lucide-react';
import { useRouter, useSearchParams } from 'next/navigation';
import { Suspense, useEffect, useState } from 'react';

const ONBOARDING_OPTIONS = [
  {
    id: 'view-tables',
    label: 'View existing tables and data',
  },
  {
    id: 'add-leads',
    label: 'Add new leads or contacts',
  },
  {
    id: 'run-enrichments',
    label: 'Run enrichments on data',
  },
  {
    id: 'setup-automations',
    label: 'Set up automations',
  },
];

const InviteOnboardingPageContent = () => {
  const { isLoaded, isSignedIn } = useAuth();
  const router = useRouter();
  const searchParams = useSearchParams();
  const workspaceName = searchParams.get('workspace') || 'this workspace';

  const [selectedOptions, setSelectedOptions] = useState<Set<string>>(new Set());
  const [isSubmitting, setIsSubmitting] = useState(false);

  // Redirect if not authenticated
  useEffect(() => {
    if (isLoaded && !isSignedIn) {
      router.push('/sign-in');
    }
  }, [isLoaded, isSignedIn, router]);

  const toggleOption = (optionId: string) => {
    setSelectedOptions((prev) => {
      const next = new Set(prev);
      if (next.has(optionId)) {
        next.delete(optionId);
      } else {
        next.add(optionId);
      }
      return next;
    });
  };

  const handleContinue = async () => {
    setIsSubmitting(true);
    // TODO: Save onboarding answers to API if needed
    // Redirect to about-you to keep onboarding order consistent
    setTimeout(() => {
      router.push('/dashboard');
    }, 100);
  };

  const handleSkip = () => {
    router.push('/dashboard');
  };

  if (!isLoaded) {
    return (
      <div className='flex min-h-screen items-center justify-center'>
        <Loader2 className="h-8 w-8 animate-spin text-primary" />
      </div>
    );
  }

  if (!isSignedIn) {
    return (
      <div className='flex min-h-screen items-center justify-center'>
        <Loader2 className="h-8 w-8 animate-spin text-primary" />
      </div>
    );
  }

  return (
    <div className='flex min-h-screen items-center justify-center p-4'>
      <div className='w-full max-w-2xl rounded-lg border border-border bg-card p-8'>
        <div className="space-y-8">
          {/* Header */}
          <div className='space-y-2 text-center'>
            <h1 className='font-bold text-3xl text-foreground'>
              Welcome to <span className="text-primary">{workspaceName}</span>!
            </h1>
            <p className="text-base text-muted-foreground">
              How are you planning to use TexAu in this workspace?
            </p>
          </div>

          {/* Options */}
          <div className="space-y-2">
            {ONBOARDING_OPTIONS.map((option) => {
              const isSelected = selectedOptions.has(option.id);
              return (
                <button
                  key={option.id}
                  onClick={() => toggleOption(option.id)}
                  className={cn(
                    'w-full rounded-lg border p-4 text-left transition-all',
                    "hover:bg-muted",
                    isSelected
                      ? "border-primary bg-accent/50"
                      : "border-border bg-background"
                  )}
                >
                  <div className="flex items-center gap-3">
                    <Checkbox
                      checked={isSelected}
                      onCheckedChange={() => toggleOption(option.id)}
                      className="shrink-0"
                    />
                    <span className={cn(
                      'font-medium text-sm',
                      isSelected ? "text-foreground" : "text-muted-foreground"
                    )}>
                      {option.label}
                    </span>
                  </div>
                </button>
              );
            })}
          </div>

          {/* Actions */}
          <div className="flex flex-col items-center gap-4 pt-4">
            <Button
              onClick={handleContinue}
              disabled={isSubmitting}
              size="lg"
              className='w-full min-w-[200px] sm:w-auto'
            >
              {isSubmitting ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  Continuing...
                </>
              ) : (
                'Continue'
              )}
            </Button>
            <Button variant="link" size="sm" onClick={handleSkip} disabled={isSubmitting}>
              Skip, take me to the workspace
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
};

const InviteOnboardingPage = () => {
  return (
    <Suspense
      fallback={
        <div className='flex min-h-screen items-center justify-center'>
          <div className='space-y-4 text-center'>
            <Loader2 className='mx-auto h-8 w-8 animate-spin text-primary' />
            <p className='text-muted-foreground text-sm'>Loading...</p>
          </div>
        </div>
      }
    >
      <InviteOnboardingPageContent />
    </Suspense>
  );
};

export default InviteOnboardingPage;
