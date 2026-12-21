import { expect, test } from '@playwright/test';
import { Bin, api, body, createSecondWorkspace, expectRefused } from '../helpers';

// API-workspace-prompts-01: create, read, update, list, delete and a cross-workspace call for
// workspace prompts. A prompt needs a model id, so the spec skips on a server with no AI model
// seeded. Bodies are from entities/requests/prompt_request.go; responses are `{ message, data }`
// and the list `{ data, pagination }` (handlers/prompts.go).

const bin = new Bin();

test.afterAll(async ({ playwright }) => {
  await bin.empty(playwright);
});

async function modelId(request: Parameters<typeof api>[0]): Promise<string | null> {
  const models = await body<Array<{ id: string }>>(await api(request).get('/ai-models'));
  return models[0]?.id ?? null;
}

const promptBody = (name: string, modelIdValue: string) => ({
  name,
  description: 'Created by the API spec',
  modelId: modelIdValue,
  userPrompt: 'Say hello to {{name}}.',
  outputType: 'text',
  temperature: '0.5',
  maxInputCharacter: 1000,
  maxOutputTokens: 200,
  isPublic: false,
});

test('API-workspace-prompts-01 create, read, update, list and delete a prompt', async ({ request }) => {
  const model = await modelId(request);
  test.skip(model === null, 'no AI models are seeded on this server');
  const http = api(request);
  const base = `/workspaces/${http.workspaceId}/prompts`;
  const name = `api-prompt-${Date.now()}`;

  const prompt = await body<{ id: string; name: string }>(await http.post(base, promptBody(name, model as string)));
  bin.also((h) => h.del(`${base}/${prompt.id}`));
  expect(prompt.name).toBe(name);

  expect(await body<{ id: string; name: string }>(await http.get(`${base}/${prompt.id}`))).toMatchObject({
    id: prompt.id,
    name,
  });

  const renamed = `${name}-renamed`;
  expect((await body<{ name: string }>(await http.put(`${base}/${prompt.id}`, { name: renamed }))).name).toBe(renamed);
  expect((await body<{ name: string }>(await http.get(`${base}/${prompt.id}`))).name).toBe(renamed);

  expect((await body<Array<{ id: string }>>(await http.get(base))).map((p) => p.id)).toContain(prompt.id);

  await body(await http.del(`${base}/${prompt.id}`));
  expect((await http.get(`${base}/${prompt.id}`)).status()).toBe(404);
  expect((await body<Array<{ id: string }>>(await http.get(base))).map((p) => p.id)).not.toContain(prompt.id);
});

test('API-workspace-prompts-01 a private prompt is not reachable through another workspace', async ({ request }) => {
  const model = await modelId(request);
  test.skip(model === null, 'no AI models are seeded on this server');
  const http = api(request);
  const base = `/workspaces/${http.workspaceId}/prompts`;
  const name = `api-prompt-scope-${Date.now()}`;
  const prompt = await body<{ id: string }>(await http.post(base, promptBody(name, model as string)));
  bin.also((h) => h.del(`${base}/${prompt.id}`));

  const second = await createSecondWorkspace(request, bin);
  test.skip('refused' in second, 'refused' in second ? second.refused : '');
  if ('refused' in second) return;
  const other = api(request, second.workspaceId);
  const theirs = `/workspaces/${second.workspaceId}/prompts`;

  await expectRefused(await other.get(`${theirs}/${prompt.id}`), name);
  await expectRefused(await other.put(`${theirs}/${prompt.id}`, { name: 'taken over' }), name);
  expect((await body<Array<{ id: string }>>(await other.get(theirs))).map((p) => p.id)).not.toContain(prompt.id);
  expect((await body<{ name: string }>(await http.get(`${base}/${prompt.id}`))).name).toBe(name);
});
