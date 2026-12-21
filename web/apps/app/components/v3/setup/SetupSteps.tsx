import { useCapabilities } from '@/providers/CapabilitiesProvider';

const STEPS = ['About you', 'Workspace', 'Keys', 'Start'] as const;

type SetupStep = (typeof STEPS)[number];
export type SetupKeyStatus = 'saved' | 'skipped';

export function SetupSteps({
  current,
  existing = false,
  keyStatus,
}: {
  readonly current: SetupStep;
  readonly existing?: boolean;
  readonly keyStatus?: SetupKeyStatus;
}) {
  const { richApiRequired } = useCapabilities();
  if (current === 'Keys' && !richApiRequired) return null;
  const steps: readonly SetupStep[] = STEPS.filter((step) =>
    (step !== 'About you' || !existing) && (step !== 'Keys' || richApiRequired)
  );
  return (
    <div>
      <p aria-hidden="true" className="text-xs font-medium min-[480px]:hidden">
        {`Step ${steps.indexOf(current) + 1} of ${steps.length} · ${current}`}
      </p>
      <ol aria-label="Setup steps" className="flex flex-wrap gap-3 text-xs max-[479px]:sr-only">
        {steps.map((label, index) => {
          const status = label === 'Keys' ? keyStatus : undefined;
          return (
            <li
              key={label}
              aria-current={label === current ? 'step' : undefined}
              className={`flex items-center gap-1.5 ${label === current ? 'font-medium' : 'text-muted-foreground'}`}
            >
              <span
                aria-hidden="true"
                className={`grid size-5 place-items-center rounded-full ${label === current ? 'bg-primary text-primary-foreground' : 'bg-muted'}`}
              >
                {index + 1}
              </span>
              <span>
                {label}
                {status === 'saved' ? ' · Saved' : status === 'skipped' ? ' · Skipped' : label === 'Keys' ? <span className="sr-only"> · Optional</span> : null}
              </span>
            </li>
          );
        })}
      </ol>
    </div>
  );
}
