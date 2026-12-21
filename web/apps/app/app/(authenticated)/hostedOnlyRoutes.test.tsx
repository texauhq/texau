import { V3Provider } from '@/providers/V3Provider';
import { cleanup, render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import TutorialTemplateSelectionPage from './onboarding/tutorial/page';
import TutorialTablePage from './onboarding/tutorial/[templateId]/page';
import ActivitiesSettingsPage from './settings/activities/page';
import ApiSettingsPage from './settings/api/page';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

class NotFound extends Error {}

vi.mock('next/navigation', () => ({
  notFound: () => {
    throw new NotFound('not found');
  },
  useParams: () => ({}),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));

vi.mock('@/env', () => ({
  env: { NEXT_PUBLIC_API_URL: 'http://localhost:8080/api/v1' },
}));

const env = vi.hoisted(() => ({ hosted: false, backlog: false }));

vi.mock('@/lib/edition', () => ({
  isHosted: () => env.hosted,
  edition: () => (env.hosted ? 'hosted' : 'oss'),
}));
vi.mock('@/lib/backlog', () => ({
  get showBacklog() {
    return env.backlog;
  },
}));

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function quietRender(page: () => ReactElement) {
  vi.spyOn(console, 'error').mockImplementation(() => undefined);
  render(
    <V3Provider initial>
      {page()}
    </V3Provider>
  );
}

test.each([
  ['the tutorial', TutorialTemplateSelectionPage],
  ['a tutorial table', TutorialTablePage],
])('%s is not found outside the hosted edition', (_name, Page) => {
  expect(() => quietRender(() => <Page />)).toThrow(NotFound);
});

test.each([
  ['API settings', ApiSettingsPage],
  ['Activity settings', ActivitiesSettingsPage],
])('%s is not found without the backlog switch', (_name, Page) => {
  expect(() => quietRender(() => <Page />)).toThrow(NotFound);
});
