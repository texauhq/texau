'use client';

import { SignUp } from '@repo/auth/components/sign-up';
import Link from 'next/link';

interface InviteLandingProps {
  sender: string;
  workspace: string;
  /** Where to go after sign-up or sign-in. */
  redirectUrl: string;
}

export const InviteLanding = ({ sender, workspace, redirectUrl }: InviteLandingProps) => {
  // Build sign-in URL with invite params for redirect after sign-in
  const signInUrl = `/sign-in?redirect_url=${encodeURIComponent(redirectUrl)}`;

  return (
    <div className='flex min-h-screen w-full flex-col bg-muted lg:flex-row'>
      {/* Left Section - Invitation Info */}
      <div className='flex flex-1 flex-col justify-center px-6 py-8 sm:px-8 sm:py-12 md:px-12 lg:px-16 xl:px-24'>
        <div className="max-w-lg space-y-6 sm:space-y-8">
          {/* Invitation Badge */}
          <div className='inline-flex w-fit items-center rounded-full bg-primary/10 px-3 py-1 font-medium text-primary text-sm'>
            You've been invited
          </div>

          {/* Main Heading - Invitation Message */}
          <div className="space-y-4">
            <p className='font-medium text-base text-muted-foreground sm:text-lg'>
              <span className='font-semibold text-primary'>{sender}</span> invited you to join
            </p>
            <h1 className='font-bold text-2xl text-primary leading-tight sm:text-3xl lg:text-4xl xl:text-5xl'>
              {workspace}
            </h1>
          </div>

          {/* Description */}
          <p className='text-base text-muted-foreground leading-relaxed sm:text-lg lg:text-xl'>
            Collaborate on tables and enrichments without managing providers yourself. Join your team and start working together.
          </p>

          {/* Benefits List */}
          <div className="space-y-3 pt-2">
            <div className="flex items-start gap-3">
              <div className='mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-primary/10'>
                <svg className='h-3 w-3 text-primary' fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7" />
                </svg>
              </div>
              <p className='text-muted-foreground text-sm sm:text-base'>
                Access shared data tables and enrichments
              </p>
            </div>
            <div className="flex items-start gap-3">
              <div className='mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-primary/10'>
                <svg className='h-3 w-3 text-primary' fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7" />
                </svg>
              </div>
              <p className='text-muted-foreground text-sm sm:text-base'>
                We manage all data providers, limits, and errors for you
              </p>
            </div>
            <div className="flex items-start gap-3">
              <div className='mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-primary/10'>
                <svg className='h-3 w-3 text-primary' fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7" />
                </svg>
              </div>
              <p className='text-muted-foreground text-sm sm:text-base'>
                Get started in under 3 minutes
              </p>
            </div>
          </div>
        </div>
      </div>

      {/* Vertical Separator */}
      <div className='hidden w-px bg-border lg:block' />

      {/* Right Section - Sign Up Component */}
      <div className='flex flex-1 flex-col justify-center px-6 py-8 sm:px-8 sm:py-12 md:px-12 lg:px-16 xl:px-24'>
        <div className='mx-auto w-full max-w-md space-y-6'>
          {/* Clerk Sign Up Component */}
          <div className='w-full [&_.cl-card]:border-0 [&_.cl-card]:bg-transparent [&_.cl-card]:shadow-none [&_.cl-rootBox]:shadow-none'>
            <SignUp forceRedirectUrl={redirectUrl} routing="hash" />
          </div>

          {/* Sign In Redirect */}
          <div className='pt-4 text-center'>
            <p className='text-muted-foreground text-sm'>
              Already have an account?{' '}
              <Link
                href={signInUrl}
                className='font-medium text-primary underline underline-offset-4 transition-colors hover:text-primary/80'
              >
                Log in
              </Link>
            </p>
          </div>
        </div>
      </div>
    </div>
  );
};
