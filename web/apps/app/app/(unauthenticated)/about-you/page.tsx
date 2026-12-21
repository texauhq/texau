'use client';

import { useV3 } from '@/providers/V3Provider';
import { useAuth, useUser } from '@repo/auth/client';
import { AboutYouV3 } from './v3/AboutYouV3';
import { Button } from '@repo/design-system/components/ui/button';
import { Input } from '@repo/design-system/components/ui/input';
import { MultiSelect } from '@repo/design-system/components/ui/multi-select';
import { cn } from '@repo/design-system/lib/utils';
import Image from 'next/image';
import { useRouter } from 'next/navigation';
import { useEffect, useState, useCallback } from 'react';

const ROLES = [
  'Sales',
  'Marketing',
  'Founder',
  'Recruiter',
  'RevOps',
  'Other',
] as const;

const COMPANY_TYPES = ['SaaS', 'Agency', 'Recruitment firm', 'other'] as const;
const EMPLOYEE_COUNTS = ['0-10', '11-50', '51-100', '101-500', '500+'] as const;
const ORG_ROLES = [
  'Sales',
  'Marketing',
  'Revenue Operations',
  'Founder',
  'Recruiter',
  'other',
] as const;
const TECH_STACK_TOOLS = [
  'Salesforce',
  'HubSpot',
  'LinkedIn Sales Navigator',
  'Apollo',
  'Instantly',
  'smartlead',
  'heyreach',
  'other',
] as const;
const MANUAL_WORKFLOWS = [
  'Lead finding',
  'lead contact enrichment',
  'CRM data updating',
  'ABM list building',
  'other',
] as const;

function stripTldFromDomain(domain: string): string {
  const cleaned = domain.trim().toLowerCase();
  if (!cleaned) {
    return '';
  }
  const firstSegment = cleaned.split('.').filter(Boolean)[0] || '';
  return firstSegment;
}

function getDomainFromEmail(email: string): string {
  const [, rawDomain] = email.split('@');
  if (!rawDomain) {
    return '';
  }
  return stripTldFromDomain(rawDomain);
}

const GOAL_BY_ROLE: Record<string, string[]> = {
  Marketing: [
    'Lead Generation',
    'Enrich Lead data',
    'Qualify ICP accounts',
    'Something else',
  ],
  Sales: [
    'Enrich Contact Data',
    'Prospect research',
    'Clean CRM data',
    'Something else',
  ],
  Founder: [
    'Growth Scaling',
    'Qualify ICP accounts',
    'Clean CRM data',
    'Something else',
  ],
  Recruiter: [
    'Track Job changes',
    'Find potential candidates',
    'Track Job postings',
    'Something else',
  ],
  RevOps: [
    'Auto update CRM data',
    'Optimize sales pipeline',
    'Manage Contact attributes',
    'Something else',
  ],
  Other: [
    'Find new leads',
    'Enrich existing list',
    'Qualify ICP accounts',
    'Something else',
  ],
};

const ALL_PRIMARY_GOALS: string[] = (() => {
  const ordered: string[] = [];
  const seen = new Set<string>();
  const roleKeys = Object.keys(GOAL_BY_ROLE);
  for (const key of roleKeys) {
    const goals = GOAL_BY_ROLE[key] || [];
    for (const goal of goals) {
      if (seen.has(goal)) {
        continue;
      }
      seen.add(goal);
      ordered.push(goal);
    }
  }
  return ordered;
})();

function buildOnboardingPayload(params: {
  selectedRole: string | null;
  selectedGoals: string[];
  companyName: string;
  companyType: string | null;
  companyTypeOther: string;
  employeeCount: string | null;
  orgRole: string | null;
  orgRoleOther: string;
  techStackTools: string[];
  techStackToolsOther: string;
  manualWorkflows: string[];
  manualWorkflowsOther: string;
}) {
  let companyTypeOtherValue: string | undefined;
  if (params.companyType === 'other') {
    companyTypeOtherValue = params.companyTypeOther.trim() || undefined;
  }

  let orgRoleOtherValue: string | undefined;
  if (params.orgRole === 'other') {
    orgRoleOtherValue = params.orgRoleOther.trim() || undefined;
  }

  let techStackToolsOtherValue: string | undefined;
  if (params.techStackTools.includes('other')) {
    techStackToolsOtherValue = params.techStackToolsOther.trim() || undefined;
  }

  let manualWorkflowsOtherValue: string | undefined;
  if (params.manualWorkflows.includes('other')) {
    manualWorkflowsOtherValue = params.manualWorkflowsOther.trim() || undefined;
  }

  const primaryGoal = params.selectedGoals[0] ?? undefined;

  return {
    role: params.selectedRole ?? undefined,
    // Current code reads `primaryGoals`, but later steps also attempt `primaryGoal`.
    primaryGoals: params.selectedGoals,
    primaryGoal,
    timestamp: new Date().toISOString(),

    // New answers (local-only / frontend personalization)
    companyName: params.companyName.trim() || undefined,
    companyType: params.companyType ?? undefined,
    companyTypeOther: companyTypeOtherValue,
    employeeCount: params.employeeCount ?? undefined,
    orgRole: params.orgRole ?? undefined,
    orgRoleOther: orgRoleOtherValue,
    techStackTools: params.techStackTools,
    techStackToolsOther: techStackToolsOtherValue,
    manualWorkflows: params.manualWorkflows,
    manualWorkflowsOther: manualWorkflowsOtherValue,
  };
}

const AboutYouPage = () => {
  const { isLoaded, isSignedIn } = useAuth();
  const { user } = useUser();
  const router = useRouter();
  const [selectedRole, setSelectedRole] = useState<string | null>(null);
  const [selectedGoals, setSelectedGoals] = useState<string[]>([]);
  const [isNavigating, setIsNavigating] = useState(false);

  const [companyName, setCompanyName] = useState('');
  const [companyNameTouched, setCompanyNameTouched] = useState(false);
  const [companyType, setCompanyType] = useState<string | null>(null);
  const [companyTypeOther, setCompanyTypeOther] = useState('');
  const [employeeCount, setEmployeeCount] = useState<string | null>(null);
  const [orgRole, setOrgRole] = useState<string | null>(null);
  const [orgRoleOther, setOrgRoleOther] = useState('');
  const [techStackTools, setTechStackTools] = useState<string[]>([]);
  const [techStackToolsOther, setTechStackToolsOther] = useState('');
  const [manualWorkflows, setManualWorkflows] = useState<string[]>([]);
  const [manualWorkflowsOther, setManualWorkflowsOther] = useState('');
  const [missingQuestionId, setMissingQuestionId] = useState<string | null>(null);

  const getFirstMissingQuestionId = useCallback((): string | null => {
    if (!selectedRole) return 'q-role';
    if (selectedGoals.length === 0) return 'q-goals';

    if (companyName.trim().length === 0) return 'q-company-name';
    if (!companyType) return 'q-company-type';
    if (employeeCount === null) return 'q-employee-count';
    if (!orgRole) return 'q-org-role';

    if (companyType === 'other' && companyTypeOther.trim().length === 0) {
      return 'q-company-type-other';
    }
    if (orgRole === 'other' && orgRoleOther.trim().length === 0) {
      return 'q-org-role-other';
    }

    return null;
  }, [
    selectedRole,
    selectedGoals.length,
    companyName,
    companyType,
    companyTypeOther,
    employeeCount,
    orgRole,
    orgRoleOther,
  ]);

  useEffect(() => {
    if (!missingQuestionId) return;
    const nextMissingId = getFirstMissingQuestionId();
    if (nextMissingId !== missingQuestionId) {
      setMissingQuestionId(nextMissingId);
    }
  }, [getFirstMissingQuestionId, missingQuestionId]);

  const handleRoleChange = (role: string) => {
    setSelectedRole(role);
  };

  // Prefill company name using user's email domain (first segment of domain).
  useEffect(() => {
    const email = user?.primaryEmailAddress?.emailAddress;
    if (!email) {
      return;
    }
    if (companyNameTouched) {
      return;
    }
    if (companyName.trim().length > 0) {
      return;
    }

    const derived = getDomainFromEmail(email);
    if (derived) {
      setCompanyName(derived);
    }
  }, [
    user?.primaryEmailAddress?.emailAddress,
    companyName,
    companyNameTouched,
  ]);

  /**
   * Defense-in-Depth: Explicit Clerk authentication check
   * Redirects unauthorized users immediately to prevent access without Clerk session
   * This protects against direct URL access, bookmarks, or expired sessions
   */
  useEffect(() => {
    if (isLoaded && !isSignedIn) {
      // User is not authenticated with Clerk - redirect to sign-in
      router.push('/sign-in');
    }
  }, [isLoaded, isSignedIn, router]);

  const handleContinue = () => {
    const missingId = getFirstMissingQuestionId();
    if (missingId) {
      setMissingQuestionId(missingId);
      document.getElementById(missingId)?.scrollIntoView({
        behavior: 'smooth',
        block: 'start',
      });
      return;
    }

    setMissingQuestionId(null);
    setIsNavigating(true);

    // Optionally save to localStorage for later use
    try {
      localStorage.setItem(
        'userOnboardingData',
        JSON.stringify(
          buildOnboardingPayload({
            selectedRole,
            selectedGoals,
            companyName,
            companyType,
            companyTypeOther,
            employeeCount,
            orgRole,
            orgRoleOther,
            techStackTools,
            techStackToolsOther,
            manualWorkflows,
            manualWorkflowsOther,
          })
        )
      );
    } catch (_error) {
      // localStorage can fail (e.g., privacy mode). Continue the flow anyway.
    }

    // Navigate to tutorial after workspace selection step is complete
    router.push('/onboarding/tutorial');
  };

  const handleSkip = () => {
    setIsNavigating(true);
    router.push('/onboarding/tutorial');
  };

  // Show loading state while Clerk is loading or user is not authenticated
  // This prevents rendering the page before authentication is verified
  if (!isLoaded || !isSignedIn) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-transparent p-4">
        <div className="flex flex-col items-center gap-4">
          <div className="h-8 w-8 animate-spin rounded-full border-primary border-b-2" />
          <p className="text-muted-foreground text-sm">
            Verifying authentication...
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-muted p-6">
      <div className="w-full max-w-[600px]">
        {/* Card Container */}
        <div className="rounded-xl bg-background px-8 py-8 shadow-lg">
          {/* Header Section */}
          <div className="mb-6">
            <div className="mb-6 flex justify-center">
              <Image
                src="/texau_v3_logo.png"
                alt="TexAu Logo"
                width={140}
                height={35}
                priority
                className="object-contain"
              />
            </div>
            <h1
              className="mb-3 text-center font-bold text-foreground text-3xl tracking-tight font-sans"
            >
              Tell us about yourself
            </h1>
            <p
              className="text-center text-muted-foreground text-base leading-snug font-sans"
            >
              Give us 30 seconds and we will tailor the perfect starting
              templates for you
            </p>
          </div>

          {/* Role Selection Section */}
          <div
            id="q-role"
            className={cn(
              'mb-6',
              missingQuestionId === 'q-role' && 'ring-2 ring-destructive/24 ring-offset-2 ring-offset-background rounded-2xl p-2'
            )}
          >
            <p
              className="mb-3 block font-semibold text-foreground text-base font-sans"
            >
              What's your role?
              <span className="text-destructive"> *</span>
            </p>
            <div className="grid grid-cols-3 gap-2.5">
              {ROLES.map((role) => {
                const isSelected = selectedRole === role;
                return (
                  <button
                    key={role}
                    type="button"
                    onClick={() => handleRoleChange(role)}
                    disabled={isNavigating}
                    className={cn(
                      'rounded-xl border-[1.5px] px-5 py-3 font-sans font-medium text-base transition-all duration-200',
                      'disabled:cursor-not-allowed disabled:opacity-50',
                      isSelected
                        ? 'border-primary bg-primary text-primary-foreground shadow-sm'
                        : 'border-border bg-muted text-muted-foreground hover:border-input hover:bg-muted/80'
                    )}
                  >
                    {role}
                  </button>
                );
              })}
            </div>
          </div>

          {/* Primary Goal Selection Section */}
          <div
            id="q-goals"
            className={cn(
              'mb-6',
              missingQuestionId === 'q-goals' && 'ring-2 ring-destructive/24 ring-offset-2 ring-offset-background rounded-2xl p-2'
            )}
          >
            <p
              className="mb-1.5 block font-semibold text-foreground text-base font-sans"
            >
              What's your primary goal?
              <span className="text-destructive"> *</span>
            </p>
            <MultiSelect
              options={ALL_PRIMARY_GOALS.map((goal) => ({
                value: goal,
                label: goal,
              }))}
              value={selectedGoals}
              onChange={setSelectedGoals}
              placeholder="Select your goals"
              disabled={isNavigating}
              className={missingQuestionId === 'q-goals' ? 'ring-2 ring-destructive/24' : undefined}
            />
          </div>

          {/* Company Name */}
          <div
            id="q-company-name"
            className={cn(
              'mb-6',
              missingQuestionId === 'q-company-name' && 'ring-2 ring-destructive/24 ring-offset-2 ring-offset-background rounded-2xl p-2'
            )}
          >
            <label
              htmlFor="companyNameInput"
              className="mb-3 block font-semibold text-foreground text-base font-sans"
            >
              Company Name
              <span className="text-destructive"> *</span>
            </label>
            <Input
              id="companyNameInput"
              value={companyName}
              placeholder="e.g., acme"
              onChange={(e) => {
                setCompanyNameTouched(true);
                setCompanyName(e.target.value);
              }}
              className="bg-muted"
              disabled={isNavigating}
            />
          </div>

          {/* Company Type */}
          <div
            id="q-company-type"
            className={cn(
              'mb-6',
              (missingQuestionId === 'q-company-type' ||
                missingQuestionId === 'q-company-type-other') &&
              'ring-2 ring-destructive/24 ring-offset-2 ring-offset-background rounded-2xl p-2'
            )}
          >
            <p
              className="mb-3 block font-semibold text-foreground text-base font-sans"
            >
              Company Type
              <span className="text-destructive"> *</span>
            </p>
            <div className="grid grid-cols-2 gap-2.5">
              {COMPANY_TYPES.map((type) => {
                const isSelected = companyType === type;
                return (
                  <button
                    key={type}
                    type="button"
                    onClick={() => {
                      setCompanyType(type);
                      if (type !== 'other') {
                        setCompanyTypeOther('');
                      }
                    }}
                    disabled={isNavigating}
                    className={cn(
                      'rounded-xl border-[1.5px] px-5 py-3 font-sans font-medium text-base transition-all duration-200',
                      'disabled:cursor-not-allowed disabled:opacity-50',
                      isSelected
                        ? 'border-primary bg-primary text-primary-foreground shadow-sm'
                        : 'border-border bg-muted text-muted-foreground hover:border-input hover:bg-muted/80'
                    )}
                  >
                    {type === 'other' ? 'Other' : type}
                  </button>
                );
              })}
            </div>
            {companyType === 'other' && (
              <div
                id="q-company-type-other"
                ref={(node) => {
                  if (node) {
                    node.scrollIntoView({
                      behavior: "smooth",
                      block: "nearest",
                    })
                  }
                }}
                className={cn(
                  'mt-3',
                  missingQuestionId === 'q-company-type-other' && 'ring-2 ring-destructive/24 rounded-xl p-2'
                )}
              >
                <label
                  htmlFor="companyTypeOtherInput"
                  className="mb-2 block font-medium text-muted-foreground text-sm font-sans"
                >
                  Other (please specify)
                  <span className="text-destructive"> *</span>
                </label>
                <Input
                  id="companyTypeOtherInput"
                  value={companyTypeOther}
                  placeholder="Type company type"
                  onChange={(e) => setCompanyTypeOther(e.target.value)}
                  className="bg-muted"
                  disabled={isNavigating}
                />
              </div>
            )}
          </div>

          {/* Employee count */}
          <div
            id="q-employee-count"
            className={cn(
              'mb-6',
              missingQuestionId === 'q-employee-count' && 'ring-2 ring-destructive/24 ring-offset-2 ring-offset-background rounded-2xl p-2'
            )}
          >
            <p
              className="mb-3 block font-semibold text-foreground text-base font-sans"
            >
              Employee count
              <span className="text-destructive"> *</span>
            </p>
            <div className="grid grid-cols-2 gap-2.5">
              {EMPLOYEE_COUNTS.map((count) => {
                const isSelected = employeeCount === count;
                return (
                  <button
                    key={count}
                    type="button"
                    onClick={() => setEmployeeCount(count)}
                    disabled={isNavigating}
                    className={cn(
                      'rounded-xl border-[1.5px] px-5 py-3 font-sans font-medium text-base transition-all duration-200',
                      'disabled:cursor-not-allowed disabled:opacity-50',
                      isSelected
                        ? 'border-primary bg-primary text-primary-foreground shadow-sm'
                        : 'border-border bg-muted text-muted-foreground hover:border-input hover:bg-muted/80'
                    )}
                  >
                    {count}
                  </button>
                );
              })}
            </div>
          </div>

          {/* What is your role in the organization? */}
          <div
            id="q-org-role"
            className={cn(
              'mb-6',
              (missingQuestionId === 'q-org-role' || missingQuestionId === 'q-org-role-other') &&
              'ring-2 ring-destructive/24 ring-offset-2 ring-offset-background rounded-2xl p-2'
            )}
          >
            <p
              className="mb-3 block font-semibold text-foreground text-base font-sans"
            >
              What is your role in the organization?
              <span className="text-destructive"> *</span>
            </p>
            <div className="grid grid-cols-3 gap-2.5">
              {ORG_ROLES.map((role) => {
                const isSelected = orgRole === role;
                return (
                  <button
                    key={role}
                    type="button"
                    onClick={() => {
                      setOrgRole(role);
                      if (role !== 'other') {
                        setOrgRoleOther('');
                      }
                    }}
                    disabled={isNavigating}
                    className={cn(
                      'rounded-xl border-[1.5px] px-4 py-3 font-sans font-medium text-sm transition-all duration-200',
                      'disabled:cursor-not-allowed disabled:opacity-50',
                      isSelected
                        ? 'border-primary bg-primary text-primary-foreground shadow-sm'
                        : 'border-border bg-muted text-muted-foreground hover:border-input hover:bg-muted/80'
                    )}
                  >
                    {role === 'other' ? 'Other' : role}
                  </button>
                );
              })}
            </div>
            {orgRole === 'other' && (
              <div
                id="q-org-role-other"
                ref={(node) => {
                  if (node) {
                    node.scrollIntoView({
                      behavior: "smooth",
                      block: "nearest",
                    })
                  }
                }}
                className={cn(
                  'mt-3',
                  missingQuestionId === 'q-org-role-other' && 'ring-2 ring-destructive/24 rounded-xl p-2'
                )}
              >
                <label
                  htmlFor="orgRoleOtherInput"
                  className="mb-2 block font-medium text-muted-foreground text-sm font-sans"
                >
                  Other (please specify)
                  <span className="text-destructive"> *</span>
                </label>
                <Input
                  id="orgRoleOtherInput"
                  value={orgRoleOther}
                  placeholder="Type your role"
                  onChange={(e) => setOrgRoleOther(e.target.value)}
                  className="bg-muted"
                  disabled={isNavigating}
                />
              </div>
            )}
          </div>

          {/* Tech stack tools */}
          <div className="mb-6">
            <p
              className="mb-3 block font-semibold text-foreground text-base font-sans"
            >
              What other tools are currently in your tech stack?
            </p>
            <MultiSelect
              options={TECH_STACK_TOOLS.filter((t) => t !== 'other').map((t) => ({
                value: t,
                label: t,
              }))}
              value={techStackTools}
              onChange={setTechStackTools}
              placeholder="Select tools"
              disabled={isNavigating}
              withOtherInput
              otherInputValue={techStackToolsOther}
              onOtherInputChange={setManualWorkflowsOther}
            />
          </div>

          {/* Workflows tired of doing manually */}
          <div className="mb-6">
            <p
              className="mb-3 block font-semibold text-foreground text-base font-sans"
            >
              Which of the following workflows are you tired of doing manually?
            </p>
            <MultiSelect
              options={MANUAL_WORKFLOWS.filter((w) => w !== 'other').map((w) => ({
                value: w,
                label: w,
              }))}
              value={manualWorkflows}
              onChange={setManualWorkflows}
              placeholder="Select workflows"
              disabled={isNavigating}
              withOtherInput
              otherInputValue={manualWorkflowsOther}
              onOtherInputChange={setManualWorkflowsOther}
            />
          </div>

          {/* Action Buttons */}
          <div className="mt-8 flex flex-col items-center gap-3">
            {/*
              Continue is gated by:
              - existing requirements (selectedRole + at least one primary goal)
              - new required star questions (Company Name, Company Type, Employee count, Org role)
              - conditional text boxes when "other" is selected for required single-select questions
            */}
            {(() => {
              const companyNameOk = companyName.trim().length > 0;
              const companyTypeOk = !!companyType;
              const employeeCountOk = !!employeeCount;
              const orgRoleOk = !!orgRole;
              const companyTypeOtherOk =
                companyType !== 'other' || companyTypeOther.trim().length > 0;
              const orgRoleOtherOk =
                orgRole !== 'other' || orgRoleOther.trim().length > 0;

              const isContinueEnabled =
                !!selectedRole &&
                selectedGoals.length > 0 &&
                companyNameOk &&
                companyTypeOk &&
                employeeCountOk &&
                orgRoleOk &&
                companyTypeOtherOk &&
                orgRoleOtherOk;

              const missingQuestionLabelById: Record<string, string> = {
                'q-role': 'Select your role.',
                'q-goals': 'Choose at least one primary goal.',
                'q-company-name': 'Enter your company name.',
                'q-company-type': 'Select your company type.',
                'q-company-type-other': 'Please specify your company type.',
                'q-employee-count': 'Select your employee count.',
                'q-org-role': 'Select your role in the organization.',
                'q-org-role-other': 'Please specify your role in the organization.',
              };

              const missingMessage =
                missingQuestionId && !isContinueEnabled
                  ? missingQuestionLabelById[missingQuestionId]
                  : null;

              return (
                <>
                  {missingMessage && (
                    <p className="text-destructive text-sm -mt-1">
                      {missingMessage}
                    </p>
                  )}
                  <button
                    type="button"
                    onClick={handleContinue}
                    disabled={isNavigating}
                    className={cn(
                      'w-full rounded-xl px-6 py-3.5 font-sans font-semibold text-base transition-all duration-200',
                      isContinueEnabled
                        ? 'bg-primary text-primary-foreground shadow-sm hover:bg-primary/90'
                        : 'bg-muted text-muted-foreground'
                    )}
                  >
                    {isNavigating ? 'Loading...' : 'Continue'}
                  </button>
                </>
              );
            })()}
            <Button
              type="button"
              variant="link"
              size="sm"
              onClick={handleSkip}
              disabled={isNavigating}
            >
              Skip for now
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
};

function AboutYouRoute() {
  const v3 = useV3();
  if (v3) {
    return <AboutYouV3 />;
  }
  return <AboutYouPage />;
}

export default AboutYouRoute;
