'use client';

import { pushDryRun } from '@/lib/pending';
import { useState } from 'react';

const STEPS = ['Object', 'Field map', 'Match rule', 'Dry run'] as const;

const DRY_RUN_RESULTS = ['Created', 'Updated', 'Skipped', 'Failed'] as const;

type Step = (typeof STEPS)[number];

export function PushWizard() {
  const [step, setStep] = useState<Step>('Object');
  const dry = step === 'Dry run' ? pushDryRun() : null;

  return (
    <div>
      <ol>
        {STEPS.map((name) => (
          <li key={name}>
            <button
              type="button"
              aria-current={step === name ? 'step' : undefined}
              onClick={() => setStep(name)}
            >
              {name}
            </button>
          </li>
        ))}
      </ol>
      {dry ? (
        <section aria-label="Dry run">
          <p>{`${dry.rows} records`}</p>
          <p>{dry.charged ? 'Charged.' : 'Not charged.'}</p>
          <ul>
            {DRY_RUN_RESULTS.map((label) => (
              <li key={label}>
                <span>{label}</span>
                {/* A dry run writes nothing, so each count stays at zero. */}
                <span>0</span>
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </div>
  );
}
