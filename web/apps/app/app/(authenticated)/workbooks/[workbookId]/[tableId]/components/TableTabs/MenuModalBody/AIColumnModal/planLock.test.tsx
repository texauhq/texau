import { hasHostedSource } from '@/lib/buildOutput';
import hostedFixture from '@/lib/__fixtures__/config.hosted.json';
import ossFixture from '@/lib/__fixtures__/config.oss.json';
import { CapabilitiesProvider } from '@/providers/CapabilitiesProvider';
import type { PlanKey } from '@/billing/billingTypes';
import type { AiModel, TableColumn } from '@/services/types';
import { cleanup, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { ProcessorConfigForm } from '../EditColumnModal/ProcessorConfigForm';
import { AIColumnForm } from './AIColumnForm';

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver =
  globalThis.ResizeObserver ??
  (ResizeObserverStub as unknown as typeof ResizeObserver);

const billingState = vi.hoisted(() => ({
  currentPlan: null as { key: PlanKey; title: string } | null,
}));

vi.mock('@/services/workspaceTablesApi', () => ({
  useWorkspaceTablesApi: () => ({
    isAuthReady: false,
    getWorkspaceTable: vi.fn(),
    getAction: vi.fn(),
    getActionChoices: vi.fn(),
    createColumn: vi.fn(),
    generatePromptFromDescription: vi.fn(),
  }),
}));

vi.mock('@/services/integrationsApi', () => ({
  useIntegrationsApi: () => ({
    isAuthReady: false,
    getConnectionsByPackageId: vi.fn(),
  }),
}));

vi.mock('@/hooks/useWorkspace', () => ({
  useWorkspace: () => ({ currentWorkspace: null }),
}));

vi.mock('@/store/hooks/useBilling', () => ({
  useBillingSubscription: () => ({ currentPlan: billingState.currentPlan }),
}));

vi.mock('../EditColumnModal/ColumnBadgeEditor', () => ({
  SlateColumnBadgeEditor: () => <div />,
}));

vi.mock('../EditColumnModal/ColumnBadgeEditor/SlateColumnBadgeEditor', () => ({
  SlateColumnBadgeEditor: () => <div />,
}));

vi.mock('./VariableMappingSection', () => ({
  VariableMappingSection: () => null,
}));

const model = {
  id: 'm1',
  name: 'GPT-5 Mini',
  isActive: true,
  isWebSearchAvailable: true,
  creditCostEstimate: 1,
  maxInputCharacter: 2000,
  maxOutputTokens: 500,
} as AiModel;

const createForm = {
  displayName: 'Analysis',
  description: 'Reads the row',
  systemPrompt: '',
  userPrompt: 'Summarise',
  modelId: 'm1',
  maxOutputTokens: 500,
  temperature: '0.1',
  maxInputCharacter: 1000,
  outputColumnFormat: 'text',
  outputType: 'text',
};

const editColumn = {
  id: 'col-1',
  type: 'ai',
  name: 'Analysis',
  description: null,
  processorConfig: {
    prompt_config: {
      system_prompt: '',
      user_prompt: 'Summarise',
      model_id: 'm1',
      temperature: '0.1',
      max_input_character: 1000,
      max_output_tokens: 500,
      output_column_format: 'text',
      output_type: 'text',
      use_web_search: false,
    },
    output_mapping: {},
  },
} as TableColumn;

const editForm = {
  displayName: 'Analysis',
  description: 'Reads the row',
  processorConfig: {
    input_mapping: {},
    output_mapping: {},
    prompt_config: {
      system_prompt: '',
      user_prompt: 'Summarise',
      model_id: 'm1',
      temperature: '0.1',
      max_input_character: 1000,
      max_output_tokens: 500,
      output_column_format: 'text',
      output_type: 'text',
      use_web_search: false,
    },
    run_settings: {
      auto_trigger: false,
      depends_on: [],
      run_conditions: '',
      trigger_columns: [],
    },
  },
};

function wrap(billing: 'oss' | 'hosted', node: ReactNode) {
  const initial = billing === 'oss' ? ossFixture : hostedFixture;
  return (
    <CapabilitiesProvider initial={initial as never} source="backend">
      {node}
    </CapabilitiesProvider>
  );
}

function renderCreate(billing: 'oss' | 'hosted') {
  render(
    wrap(
      billing,
      <AIColumnForm
        formData={createForm}
        onChange={() => undefined}
        tableColumns={[]}
        needsWebSearch={false}
        onWebSearchChange={() => undefined}
        aiModels={[model]}
      />
    )
  );
}

function renderEdit(billing: 'oss' | 'hosted') {
  render(
    wrap(
      billing,
      <ProcessorConfigForm
        formData={editForm}
        onChange={() => undefined}
        column={editColumn}
        tableId="table-1"
        aiModels={[model]}
      />
    )
  );
}

afterEach(() => {
  billingState.currentPlan = null;
  cleanup();
});

function webSearch(id: 'webSearch' | 'needs-web-search') {
  const node = document.getElementById(id);
  if (!node) {
    throw new Error(`missing switch #${id}`);
  }
  return node as HTMLButtonElement;
}

function expectUnlocked(id: 'webSearch' | 'needs-web-search') {
  expect(webSearch(id).disabled).toBe(false);
  expect(screen.getByLabelText('System Prompt')).toBeTruthy();
  expect(screen.getAllByText('Temperature').length).toBeGreaterThan(0);
  expect(screen.queryByText(/plan locked/i)).toBeNull();
  expect(screen.queryByText('Not available in this plan')).toBeNull();
}

function expectLocked(id: 'webSearch' | 'needs-web-search') {
  expect(webSearch(id).disabled).toBe(true);
  expect(screen.queryByLabelText('System Prompt')).toBeNull();
  expect(screen.queryAllByText('Temperature')).toEqual([]);
}

test('create form unlocks web search, system prompt and temperature when billing is off and there is no plan', () => {
  renderCreate('oss');
  expectUnlocked('webSearch');
  expect(screen.queryByText('Starter plan locked to GPT-5 Mini')).toBeNull();
});

test('create form stays unlocked when billing is off even if a starter plan is still in the store', () => {
  billingState.currentPlan = { key: 'starter_plan', title: 'Starter' };
  renderCreate('oss');
  expectUnlocked('webSearch');
});

test.runIf(hasHostedSource)('create form stays locked for a hosted starter plan', () => {
  billingState.currentPlan = { key: 'starter_plan', title: 'Starter' };
  renderCreate('hosted');
  expectLocked('webSearch');
  expect(screen.getByText('Starter plan locked to GPT-5 Mini')).toBeTruthy();
});

test.runIf(hasHostedSource)('create form stays locked on hosted when the plan has not loaded', () => {
  renderCreate('hosted');
  expectLocked('webSearch');
});

test('create form unlocks a hosted teams plan', () => {
  billingState.currentPlan = { key: 'teams_plan', title: 'Teams' };
  renderCreate('hosted');
  expectUnlocked('webSearch');
});

test('edit form unlocks the same fields when billing is off and there is no plan', () => {
  renderEdit('oss');
  expectUnlocked('needs-web-search');
});

test('edit form stays unlocked when billing is off even if a starter plan is still in the store', () => {
  billingState.currentPlan = { key: 'starter_plan', title: 'Starter' };
  renderEdit('oss');
  expectUnlocked('needs-web-search');
});

test.runIf(hasHostedSource)('edit form stays locked on hosted when the plan has not loaded', () => {
  renderEdit('hosted');
  expectLocked('needs-web-search');
});

test('edit form unlocks a hosted teams plan', () => {
  billingState.currentPlan = { key: 'teams_plan', title: 'Teams' };
  renderEdit('hosted');
  expectUnlocked('needs-web-search');
});

test.each(['platform_plan', 'cloud_plan'] as const)(
  'both forms stay unlocked for a hosted %s',
  (key) => {
    billingState.currentPlan = { key, title: key };
    renderCreate('hosted');
    expectUnlocked('webSearch');
    cleanup();
    renderEdit('hosted');
    expectUnlocked('needs-web-search');
  }
);
