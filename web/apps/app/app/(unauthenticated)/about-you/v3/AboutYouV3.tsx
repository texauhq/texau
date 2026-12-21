'use client';

import { SetupSteps } from '@/components/v3/setup/SetupSteps';
import { isHosted } from '@/lib/edition';
import {
  type AccountFailure,
  type AccountResult,
  ensureAccount,
  withRetry,
} from '@/lib/ensureAccount';
import { ownWorkspaceHref } from '@/lib/ownWorkspace';
import { createApiClient } from '@/services/apiClient';
import { useAuth, useUser } from '@repo/auth/client';
import { Checkbox } from '@repo/design-system/components/ui/checkbox';
import {
  RadioGroup,
  RadioGroupItem,
} from '@repo/design-system/components/ui/radio-group';
import { Button } from '@repo/design-system/components/ui/button';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@repo/design-system/components/ui/select';
import { useRouter } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';
import { AccountFailureBanner } from '../../components/AccountFailureBanner';
import { AuthFrame, Banner } from '../../components/AuthFrame';

// The keys are stored and reach analytics, so they stay the same when a label changes.
const ROLES = [
  { key: 'sdr_bdr', label: 'SDR or BDR' },
  { key: 'account_executive', label: 'Account executive' },
  { key: 'revops_gtm', label: 'RevOps or GTM engineer' },
  { key: 'founder', label: 'Founder' },
  { key: 'agency', label: 'Agency' },
  { key: 'marketing', label: 'Marketing' },
  { key: 'other', label: 'Other' },
] as const;

const TEAMS = [
  { key: '1', label: 'Just me' },
  { key: '2_10', label: '2 to 10' },
  { key: '11_50', label: '11 to 50' },
  { key: '50_plus', label: '50+' },
] as const;

// start is the goal that the Start screen reads from the URL.
const GOALS = [
  {
    key: 'enrich_list',
    label: 'Find emails and phones for a list I have',
    start: 'list',
  },
  {
    key: 'build_list',
    label: 'Build a list of companies or people from scratch',
    start: 'search',
  },
  {
    key: 'ai_columns',
    label: 'Score or write copy with AI columns',
    start: 'ai',
  },
  { key: 'crm_sync', label: 'Keep my CRM up to date', start: 'crm' },
] as const;

function labelOf(
  options: readonly { key: string; label: string }[],
  key: string
): string {
  return options.find((option) => option.key === key)?.label ?? '';
}

// Self-host only. The backend keeps no question list; question ids are frontend-defined UUIDs.
export const QUESTION_IDS = {
  role: '13060367-1dc8-4c54-89bb-cf83d82a0c55',
  team: 'd7033431-edeb-4c8d-b85d-62c870e2e525',
  goals: 'c0e8814d-cdb6-4992-af45-e0a14141f8bb',
} as const;

const SKIP_WAIT_MS = 5000;

type Answers = { role: string; team: string; goals: string[] };

// The answers this tab sent, so that Back shows them and an empty form does not replace them.
const SAVED_KEY = 'v3_about_you';

function readSaved(userId: string | undefined): Answers | null {
  try {
    const saved = JSON.parse(sessionStorage.getItem(SAVED_KEY) ?? 'null');
    return userId && saved?.userId === userId ? saved.answers : null;
  } catch {
    return null;
  }
}

function writeSaved(userId: string | undefined, answers: Answers | null) {
  try {
    if (userId && answers) {
      sessionStorage.setItem(SAVED_KEY, JSON.stringify({ userId, answers }));
    } else {
      sessionStorage.removeItem(SAVED_KEY);
    }
  } catch {
    // Private mode can refuse storage. Back then shows an empty form.
  }
}

const goalsIn = (answers: Answers | null) =>
  GOALS.filter((goal) => answers?.goals.includes(goal.key));

export function AboutYouV3() {
  const router = useRouter();
  // No Redux store on unauthenticated routes, so no useApiClient here.
  const { isLoaded, isSignedIn, getToken } = useAuth();
  const { user } = useUser();
  const hosted = isHosted();
  const [saving, setSaving] = useState(false);
  const [role, setRole] = useState('');
  const [team, setTeam] = useState('');
  const [goals, setGoals] = useState<string[]>([]);
  const [failed, setFailed] = useState(false);
  const [accountFailure, setAccountFailure] = useState<AccountFailure | null>(
    null
  );
  // The running or finished account request. Empty before the first one and after a failure.
  const account = useRef<Promise<AccountResult> | null>(null);
  const [skipping, setSkipping] = useState(false);
  // Set from Continue until its save ends.
  const sending = useRef<Answers | null>(null);
  const left = useRef(false);
  const mounted = useRef(false);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  function setUpAccount(): Promise<AccountResult> {
    if (account.current) {
      return account.current;
    }
    setAccountFailure(null);
    const request = ensureAccount(getToken, {
      firstName: user?.firstName,
      lastName: user?.lastName,
    }).then((result) => {
      if (!result.ok) {
        account.current = null;
        if (mounted.current) {
          setAccountFailure(result.reason);
        }
      }
      return result;
    });
    account.current = request;
    return request;
  }

  // Clerk sign-up does not make the backend user, so this first screen does.
  useEffect(() => {
    if (!hosted || !isLoaded) {
      return;
    }
    if (isSignedIn) {
      void setUpAccount();
    } else {
      router.replace('/sign-in');
    }
    // biome-ignore lint/correctness/useExhaustiveDependencies: once per sign-in, not per render
  }, [hosted, isLoaded, isSignedIn]);

  const userId = user?.id;
  useEffect(() => {
    const saved = hosted ? readSaved(userId) : null;
    if (saved) {
      setRole(saved.role);
      setTeam(saved.team);
      setGoals(saved.goals);
    }
  }, [hosted, userId]);

  function toggleGoal(goal: string) {
    setGoals((current) =>
      current.includes(goal)
        ? current.filter((item) => item !== goal)
        : [...current, goal]
    );
  }

  // Without answers the backend keeps the ones it has.
  function save(onboardingAnswers?: Record<string, unknown>): Promise<unknown> {
    return withRetry(async (signal) =>
      createApiClient((await getToken()) ?? '').put(
        '/users/me',
        {
          isOnboarded: true,
          ...(onboardingAnswers ? { onboardingAnswers } : {}),
        },
        { signal }
      )
    );
  }

  function goOn(result: AccountResult | null, goal?: string) {
    // Skip can overtake Continue. Only the first one moves on.
    if (!mounted.current || left.current) {
      return;
    }
    left.current = true;
    // Stay busy until the next screen takes over.
    if (result?.ok && result.pendingInvites + result.joinableWorkspaces > 0) {
      router.push(
        goal ? `/select-workspace?goal=${goal}` : '/select-workspace'
      );
    } else {
      router.push(ownWorkspaceHref(0, goal));
    }
  }

  async function skip() {
    if (!hosted) {
      return leaveSelfHosted();
    }
    setSkipping(true);
    const kept = sending.current ?? readSaved(userId);
    const setUp = setUpAccount();
    if (!sending.current) {
      // Nobody waits for this save, and it needs the account.
      setUp
        .then((result) =>
          result.ok || result.reason === 'temporary'
            ? save(kept ? undefined : { version: 1, skipped: true })
            : undefined
        )
        .catch(() => undefined);
    }
    const result = await Promise.race([
      setUp,
      new Promise<null>((resolve) =>
        setTimeout(() => resolve(null), SKIP_WAIT_MS)
      ),
    ]);
    if (result && !result.ok && result.reason !== 'temporary') {
      // Every next screen would refuse this account too. The banner says what to do.
      setSkipping(false);
      return;
    }
    goOn(result, goalsIn(kept)[0]?.start);
  }

  async function continueSetup() {
    setSaving(true);
    setFailed(false);
    if (!hosted) {
      return continueSelfHosted();
    }
    const before = readSaved(userId);
    const filled = role || team || goals.length > 0;
    const answers = filled ? { role, team, goals } : before;
    sending.current = answers;
    const result = await setUpAccount();
    if (!result.ok) {
      // The banner says why.
      sending.current = null;
      setSaving(false);
      return;
    }
    const chosen = goalsIn(answers);
    // Before the answer arrives: Skip and then Back can be faster.
    writeSaved(userId, answers);
    try {
      await save(
        filled
          ? {
              version: 1,
              ...(role ? { role } : {}),
              ...(team ? { teamSize: team } : {}),
              ...(chosen.length > 0
                ? { goals: chosen.map((goal) => goal.key) }
                : {}),
            }
          : undefined
      );
    } catch {
      writeSaved(userId, before);
      sending.current = null;
      setFailed(true);
      setSaving(false);
      return;
    }
    sending.current = null;
    goOn(result, chosen[0]?.start);
  }

  // Finished or skipped, the user is onboarded. Best effort: a failed flag
  // write must not keep them on this screen, and nothing in v3 asks again.
  async function leaveSelfHosted() {
    setSaving(true);
    try {
      const client = createApiClient((await getToken()) ?? '');
      await client.put('/users/me', { isOnboarded: true });
    } catch {
      // ignored, see above
    }
    router.push(ownWorkspaceHref(0));
  }

  async function continueSelfHosted() {
    // The route takes exactly one answer field, so empty answers are not sent.
    const answers = [
      role
        ? {
            questionId: QUESTION_IDS.role,
            answerData: { answerText: labelOf(ROLES, role) },
          }
        : null,
      team
        ? {
            questionId: QUESTION_IDS.team,
            answerData: { answerText: labelOf(TEAMS, team) },
          }
        : null,
      goals.length > 0
        ? {
            questionId: QUESTION_IDS.goals,
            answerData: {
              answerTextArray: goals.map((goal) => labelOf(GOALS, goal)),
            },
          }
        : null,
    ].filter((answer) => answer !== null);
    try {
      if (answers.length > 0) {
        const client = createApiClient((await getToken()) ?? '');
        const results = await Promise.allSettled(
          answers.map(({ questionId, answerData }) =>
            client.post(`/onboarding/questionnaire/${questionId}`, answerData)
          )
        );
        if (results.some((result) => result.status === 'rejected')) {
          throw new Error('Questionnaire answer failed');
        }
      }
    } catch {
      setFailed(true);
      setSaving(false);
      return;
    }
    await leaveSelfHosted();
  }

  return (
    <AuthFrame
      title="About you"
      sub={
        hosted
          ? 'All optional. Your first goal decides what we show you first.'
          : 'All optional. It sets what you see first, nothing else.'
      }
      top={<SetupSteps current="About you" />}
    >
      <form
        className="flex flex-col gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          continueSetup();
        }}
      >
        {accountFailure ? (
          <AccountFailureBanner
            reason={accountFailure}
            onRetry={() => void setUpAccount()}
          />
        ) : null}
        {failed ? (
          <Banner
            title="Your answers did not save"
            action={
              <Button
                type="submit"
                variant="outline"
                size="sm"
                disabled={saving}
              >
                Try again
              </Button>
            }
          >
            The server did not answer. Your choices are still here.
          </Banner>
        ) : null}
        <div className="flex flex-col gap-1.5">
          <label htmlFor="ob-role" className="font-medium text-sm">
            Your role
          </label>
          <Select
            value={role}
            onValueChange={(value) =>
              setRole(value === 'no-answer' ? '' : value)
            }
            disabled={saving}
          >
            <SelectTrigger id="ob-role" className="w-full">
              <SelectValue placeholder="Choose one" />
            </SelectTrigger>
            <SelectContent>
              {role ? (
                <SelectItem value="no-answer">Clear role</SelectItem>
              ) : null}
              {ROLES.map((item) => (
                <SelectItem key={item.key} value={item.key}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <fieldset disabled={saving} className="flex flex-col gap-1.5">
          <legend id="ob-team" className="mb-1.5 font-medium text-sm">
            Team size
          </legend>
          <RadioGroup
            aria-labelledby="ob-team"
            value={team}
            onValueChange={setTeam}
            className="grid grid-cols-2 gap-x-3 gap-y-2 min-[375px]:grid-cols-4"
          >
            {TEAMS.map((item) => (
              <label
                key={item.key}
                className="flex min-h-6 items-center gap-1.5 text-sm"
              >
                <RadioGroupItem value={item.key} />
                {item.label}
              </label>
            ))}
          </RadioGroup>
          {team ? (
            <Button
              type="button"
              variant="link"
              className="h-auto self-start p-0 text-xs"
              onClick={() => setTeam('')}
            >
              Clear team size
            </Button>
          ) : null}
        </fieldset>
        <fieldset disabled={saving} className="flex flex-col gap-2">
          <legend className="mb-1.5 font-medium text-sm">
            What do you want to do first
          </legend>
          {GOALS.map((goal) => (
            <label
              key={goal.key}
              className="flex min-h-8 items-start gap-2 py-1 text-sm"
            >
              <Checkbox
                className="mt-0.5"
                checked={goals.includes(goal.key)}
                onCheckedChange={() => toggleGoal(goal.key)}
              />
              {goal.label}
            </label>
          ))}
        </fieldset>
        <div className="flex justify-end gap-2">
          <Button
            type="button"
            variant="ghost"
            disabled={hosted ? skipping : saving}
            aria-busy={skipping}
            onClick={() => void skip()}
          >
            Skip
          </Button>
          <Button
            type="submit"
            disabled={saving || skipping}
            aria-busy={saving}
          >
            {saving ? 'Saving' : 'Continue'}
          </Button>
        </div>
      </form>
    </AuthFrame>
  );
}
