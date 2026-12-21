import { expect, test } from 'vitest';
import { buildHttpCurlCommand } from './curlBuilder';

test('buildHttpCurlCommand formats POST unmasked when maskSecrets=false and strips optional ? tokens', () => {
  const curl = buildHttpCurlCommand({
    method: 'POST',
    url: 'https://api.example.com/users/{id}?q=old#frag',
    headers: [
      { key: 'Authorization', value: 'Bearer secret-token' },
      { key: 'Content-Type', value: 'application/json' },
    ],
    pathParams: [{ key: 'id', columnId: 'col_1', rawValue: '' }],
    queryParams: [{ key: 'q', columnId: '', rawValue: "o'reilly" }],
    bodyJson: '{"email":"{{col_2?}}"}',
    tableColumns: [
      { id: 'col_1', displayName: 'User ID' },
      { id: 'col_2', displayName: 'Email' },
    ],
    sampleRow: {
      col_1: '42',
      col_2: 'ada@example.com',
    },
    maskSecrets: false,
  });

  expect(curl).toBe(
    [
      "curl -X POST 'https://api.example.com/users/42?q=o'\\''reilly#frag'",
      "  -H 'Authorization: Bearer secret-token'",
      "  -H 'Content-Type: application/json'",
      "  -d '{\"email\":\"ada@example.com\"}'",
    ].join(' \\\n')
  );
});

test('buildHttpCurlCommand masks secrets by default and strips control characters', () => {
  const curl = buildHttpCurlCommand({
    method: 'GET',
    url: 'https://user:pass@api.example.com/ping?api_key=real-key\r\n',
    headers: [
      { key: 'Authorization', value: 'Bearer my-secret\n' },
      { key: 'X-API-Key', value: 'secret-123' },
    ],
    pathParams: [],
    queryParams: [],
    bodyJson: '{"ignored":true}',
    tableColumns: [],
    sampleRow: null,
  });

  expect(curl).toBe(
    [
      "curl -X GET 'https://***@api.example.com/ping?api_key=***'",
      "  -H 'Authorization: Bearer ***'",
      "  -H 'X-API-Key: ***'",
    ].join(' \\\n')
  );
});
