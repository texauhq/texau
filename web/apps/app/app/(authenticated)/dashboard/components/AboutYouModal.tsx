'use client';

import { Button } from '@repo/design-system/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogTitle,
} from '@repo/design-system/components/ui/dialog';
import { cn } from '@repo/design-system/lib/utils';
import { useRouter } from 'next/navigation';
import { useRef, useState } from 'react';
import { useDispatch } from 'react-redux';
import { useOnboardingApi } from '@/services/onboardingApi';
import type { AppDispatch } from '@/store';
import { updateUserOptimistically } from '@/store/slices/userSlice';

const LOOM_EMBED_URL = process.env.NEXT_PUBLIC_LOOM_EMBED_URL ?? '';
const hasVideo = Boolean(LOOM_EMBED_URL);

const ROLES = ['Sales', 'Marketing', 'Founder', 'Recruiter', 'RevOps', 'Other'] as const;
const EMPLOYEE_COUNTS = ['0-10', '11-50', '51-100', '101-500', '500+'] as const;
const GOAL_BY_ROLE: Record<string, string[]> = {
  Marketing: ['Lead Generation', 'Enrich Lead data', 'Qualify ICP accounts', 'Something else'],
  Sales: ['Enrich Contact Data', 'Prospect research', 'Clean CRM data', 'Something else'],
  Founder: ['Growth Scaling', 'Qualify ICP accounts', 'Clean CRM data', 'Something else'],
  Recruiter: ['Track Job changes', 'Find potential candidates', 'Track Job postings', 'Something else'],
  RevOps: ['Auto update CRM data', 'Optimize sales pipeline', 'Manage Contact attributes', 'Something else'],
  Other: ['Find new leads', 'Enrich existing list', 'Qualify ICP accounts', 'Something else'],
};

// Single continuous gradient stretched across however many steps this run has
// (4 when the intro video is configured, 3 when it's skipped entirely).
const PROGRESS_GRADIENT = 'linear-gradient(90deg, var(--primary) 0%, color-mix(in srgb, var(--primary) 70%, var(--destructive)) 33.33%, #D4527A 66.66%, #F5A020 100%)';
const TOTAL_STEPS = hasVideo ? 4 : 3;
// background-position for each segment so it shows the right slice of the (TOTAL_STEPS*100)%-wide bg
const SEGMENT_POSITIONS = Array.from({ length: TOTAL_STEPS }, (_, i) =>
  `${(i / (TOTAL_STEPS - 1)) * 100}%`
);

type Props = { onDone: () => void; isInvited?: boolean };

// Lighter blue palette

export function AboutYouModal({ onDone, isInvited = false }: Props) {
  const router = useRouter();
  const dispatch = useDispatch<AppDispatch>();
  const { completeOnboarding, isAuthReady } = useOnboardingApi();
  const finishCalledRef = useRef(false);

  const [step, setStep] = useState(1);
  const [role, setRole] = useState<string | null>(null);
  const [goal, setGoal] = useState<string | null>(null);
  const [teamSize, setTeamSize] = useState<string | null>(null);
  const [iframeLoaded, setIframeLoaded] = useState(false);

  const goals = role ? (GOAL_BY_ROLE[role] ?? []) : [];

  const saveAnswers = () => {
    try {
      localStorage.setItem(
        'userOnboardingData',
        JSON.stringify({ role, primaryGoal: goal, employeeCount: teamSize, timestamp: new Date().toISOString() })
      );
    } catch {
      // localStorage can fail in private mode
    }
  };

  const handleFinish = async (startTour: boolean) => {
    if (finishCalledRef.current) return;
    finishCalledRef.current = true;
    try {
      if (isAuthReady) {
        const raw = localStorage.getItem('userOnboardingData');
        const onboardingAnswers = raw ? (JSON.parse(raw) as Record<string, unknown>) : undefined;
        await completeOnboarding(onboardingAnswers);
        dispatch(updateUserOptimistically({ isOnboarded: true }));
      }
    } catch {
      // best-effort — don't block navigation
    } finally {
      onDone();
      if (!isInvited) router.push(startTour ? '/workbooks?tour=1' : '/workbooks');
    }
  };

  const goToVideo = () => setStep(4);

  const handleStep3Complete = () => {
    saveAnswers();
    if (hasVideo) {
      goToVideo();
    } else {
      handleFinish(true);
    }
  };

  const isVideoStep = step === 4;

  return (
    <Dialog open onOpenChange={() => {}}>
      <DialogContent
        aria-describedby={undefined}
        className={cn(
          'flex w-full flex-col gap-0 overflow-hidden p-0 transition-[max-width] duration-500 ease-[cubic-bezier(0.34,1.56,0.64,1)]',
          isVideoStep ? 'sm:max-w-[960px]' : 'sm:max-w-[620px]'
        )}
        onInteractOutside={(event) => event.preventDefault()}
        closeButtonClassName="hidden"
      >
        <DialogTitle className="sr-only">About you onboarding</DialogTitle>
        {/* Progress bar */}
        <div className="flex items-center gap-3 px-8 pt-7">
          <div className="flex flex-1 items-center gap-1.5">
            {SEGMENT_POSITIONS.map((pos, i) => (
              <div
                key={pos}
                className="h-1.5 flex-1 rounded-full transition-all duration-500"
                style={i + 1 <= step
                  ? { background: PROGRESS_GRADIENT, backgroundSize: `${TOTAL_STEPS * 100}% 100%`, backgroundPosition: pos }
                  : { background: 'var(--muted)' }
                }
              />
            ))}
          </div>
        </div>

        {/* ── Steps 1–3: fixed size, slide animation via translateX ── */}
        {!isVideoStep && (
          // Height covers Step 2's content (4 stacked full-width goal options — taller than
          // Steps 1/3's 2-column grids) plus its Skip link; a shorter box clipped Skip off
          // the bottom via overflow-hidden for roles with longer goal lists.
          <div className="relative h-[480px] overflow-hidden px-8 pt-5 pb-8">
            {/* Step 1 */}
            <div
              inert={step !== 1}
              className="absolute inset-x-8 top-5 bottom-8 flex flex-col transition-all duration-300 ease-in-out"
              style={{ transform: `translateX(${(1 - step) * 110}%)`, opacity: step === 1 ? 1 : 0, pointerEvents: step === 1 ? 'auto' : 'none' }}
            >
              <p className="mb-0.5 text-xs font-semibold uppercase tracking-widest text-muted-foreground">Step 1 of 3</p>
              <h2 className="mb-1 font-bold text-foreground text-2xl">Who are you?</h2>
              <p className="mb-5 text-muted-foreground text-sm">Help us tailor TexAu to your workflow</p>
              <div className="grid grid-cols-2 gap-2.5">
                {ROLES.map((r) => (
                  <Button key={r} type="button" variant={role === r ? 'secondary' : 'outline'} onClick={() => setRole(r)} className="h-auto justify-start whitespace-normal py-3 text-left">
                    {r}
                  </Button>
                ))}
              </div>
              <div className="mt-auto pt-6">
                <Button type="button" size="lg" className="w-full" disabled={!role} onClick={() => setStep(2)}>
                  Next →
                </Button>
                <Button type="button" variant="link" className="mt-3 w-full" onClick={() => handleFinish(true)}>
                  Skip for now
                </Button>
              </div>
            </div>

            {/* Step 2 */}
            <div
              inert={step !== 2}
              className="absolute inset-x-8 top-5 bottom-8 flex flex-col transition-all duration-300 ease-in-out"
              style={{ transform: `translateX(${(2 - step) * 110}%)`, opacity: step === 2 ? 1 : 0, pointerEvents: step === 2 ? 'auto' : 'none' }}
            >
              <p className="mb-0.5 text-xs font-semibold uppercase tracking-widest text-muted-foreground">Step 2 of 3</p>
              <h2 className="mb-1 font-bold text-foreground text-2xl">Primary goal?</h2>
              <p className="mb-5 text-muted-foreground text-sm">What are you looking to achieve with TexAu?</p>
              <div className="flex flex-col gap-2.5">
                {goals.map((g) => (
                  <Button key={g} type="button" variant={goal === g ? 'secondary' : 'outline'} onClick={() => setGoal(g)} className="h-auto justify-start whitespace-normal py-3 text-left">
                    {g}
                  </Button>
                ))}
              </div>
              <div className="mt-auto pt-5 flex gap-2.5">
                <Button type="button" variant="outline" size="lg" className="flex-1" onClick={() => setStep(1)}>
                  ← Back
                </Button>
                <Button type="button" size="lg" className="flex-1" disabled={!goal} onClick={() => setStep(3)}>
                  Next →
                </Button>
              </div>
              <Button type="button" variant="link" className="mt-3 w-full" onClick={() => handleFinish(true)}>
                Skip for now
              </Button>
            </div>

            {/* Step 3 */}
            <div
              inert={step !== 3}
              className="absolute inset-x-8 top-5 bottom-8 flex flex-col transition-all duration-300 ease-in-out"
              style={{ transform: `translateX(${(3 - step) * 110}%)`, opacity: step === 3 ? 1 : 0, pointerEvents: step === 3 ? 'auto' : 'none' }}
            >
              <p className="mb-0.5 text-xs font-semibold uppercase tracking-widest text-muted-foreground">Step 3 of 3</p>
              <h2 className="mb-1 font-bold text-foreground text-2xl">Team size?</h2>
              <p className="mb-5 text-muted-foreground text-sm">How many people are on your team?</p>
              <div className="grid grid-cols-2 gap-2.5">
                {EMPLOYEE_COUNTS.map((count) => (
                  <Button key={count} type="button" variant={teamSize === count ? 'secondary' : 'outline'} className="h-auto justify-start whitespace-normal py-3 text-left" onClick={() => setTeamSize(count)}>
                    {count}
                  </Button>
                ))}
              </div>
              <div className="mt-auto pt-6 flex gap-2.5">
                <Button type="button" variant="outline" size="lg" className="flex-1" onClick={() => setStep(2)}>
                  ← Back
                </Button>
                <Button type="button" size="lg" className="flex-1" disabled={!teamSize} onClick={handleStep3Complete}>
                  Continue →
                </Button>
              </div>
              <Button type="button" variant="link" className="mt-3 w-full" onClick={() => handleFinish(true)}>
                Skip for now
              </Button>
            </div>
          </div>
        )}

        {/* ── Step 4: Video ── */}
        {isVideoStep && (
          <div className="px-8 pt-5 pb-8">
            <h2 className="mb-1 font-bold text-foreground text-2xl">See TexAu in action</h2>
            <p className="mb-4 text-muted-foreground text-sm">Watch how to automate your GTM workflows in minutes</p>

            <div
              className="relative overflow-hidden rounded-lg bg-muted"
              style={{ aspectRatio: '16/9' }}
            >
              {!iframeLoaded && (
                <div className="absolute inset-0 flex items-center justify-center">
                  <div className="h-9 w-9 animate-spin rounded-full border-4 border-border border-t-primary" />
                </div>
              )}
              <iframe
                src={LOOM_EMBED_URL}
                title="TexAu intro video"
                allow="fullscreen"
                allowFullScreen
                onLoad={() => setIframeLoaded(true)}
                className={cn(
                  'absolute inset-0 h-full w-full transition-opacity duration-500',
                  iframeLoaded ? 'opacity-100' : 'opacity-0'
                )}
              />
            </div>

            <Button type="button" size="lg" className="w-full" onClick={() => handleFinish(true)}>
              Start exploring →
            </Button>
            <Button type="button" variant="link" className="mt-3 w-full" onClick={() => handleFinish(false)}>
              Skip for now
            </Button>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
