// @vitest-environment node
import http from 'node:http';
import { PassThrough, Readable } from 'node:stream';
import { expect, test, vi } from 'vitest';
import {
  isDisallowedIp,
  pinnedLookup,
  pinnedRequest,
  readCapped,
  vettedAddresses,
} from './guard';

const blocked = [
  '127.0.0.1',
  '10.1.2.3',
  '0.0.0.0',
  '169.254.169.254',
  '172.16.0.1',
  '192.168.1.1',
  '100.64.0.1',
  '100.100.100.200',
  '198.18.0.1',
  '198.19.255.1',
  '224.0.0.1',
  '::',
  '::1',
  'fe80::1',
  'fd00::1',
  '::ffff:172.16.0.1',
  '::ffff:ac10:1',
  '::ffff:7f00:1',
  '[::1]',
];

test('disallowed ranges include the self-host gaps', () => {
  for (const ip of blocked) {
    expect(isDisallowedIp(ip), ip).toBe(true);
  }
  expect(isDisallowedIp('203.0.113.9')).toBe(false);
  expect(isDisallowedIp('8.8.8.8')).toBe(false);
  expect(isDisallowedIp('2606:4700:4700::1111')).toBe(false);
});

test('a name is rejected when any resolved address is private', async () => {
  await expect(
    vettedAddresses('dual.example', async () => [
      { address: '203.0.113.9', family: 4 },
      { address: '10.0.0.1', family: 4 },
    ])
  ).rejects.toThrow(/private or internal/);
});

test('a public name is kept and the lookup returns only those addresses', async () => {
  const records = await vettedAddresses('ok.example', async () => [
    { address: '203.0.113.9', family: 4 },
    { address: '2001:db8::1', family: 6 },
  ]);
  const lookup = pinnedLookup(records);
  const all = await new Promise<unknown>((resolve, reject) => {
    lookup('ok.example', { all: true }, (err, addresses) => {
      if (err) {
        reject(err);
        return;
      }
      resolve(addresses);
    });
  });
  expect(all).toEqual([
    { address: '203.0.113.9', family: 4 },
    { address: '2001:db8::1', family: 6 },
  ]);
  const one = await new Promise<string>((resolve, reject) => {
    lookup('ok.example', {}, (err, address) => {
      if (err || typeof address !== 'string') {
        reject(err ?? new Error('missing'));
        return;
      }
      resolve(address);
    });
  });
  expect(one).toBe('203.0.113.9');
});

test('an IPv6 literal in brackets is checked, not looked up', async () => {
  const lookup = async () => {
    throw new Error('should not resolve');
  };
  await expect(vettedAddresses('[::1]', lookup)).rejects.toThrow(
    /private or internal/
  );
  await expect(vettedAddresses('localhost', lookup)).rejects.toThrow(
    /localhost/
  );
});

test('a chunked body stops at the byte cap', async () => {
  const stream = Readable.from([Buffer.alloc(8), Buffer.alloc(8)]);
  await expect(readCapped(stream, 10, undefined)).resolves.toEqual({
    ok: false,
    reason: 'too-large',
  });
  const small = Readable.from([Buffer.from('{"ok":true}')]);
  await expect(readCapped(small, 100, undefined)).resolves.toEqual({
    ok: true,
    text: '{"ok":true}',
  });
});

test.each([
  '64:ff9b::c000:201',
  '64:ff9b:1::c000:201',
  '64:ff9b:1:ffff:ffff:ffff:ffff:ffff',
  '64:ff9b:0:1::7f00:1',
  '64:ff9b:ffff:ffff:ffff:ffff:ffff:ffff',
  '::ffff:0:0:0',
  '2001::',
  'feff::',
  '192.0.0.255',
])('address policy excludes special-purpose address %s', (ip) => {
  expect(isDisallowedIp(ip)).toBe(true);
});

test.each([
  [302, '0', 'redirect'],
  [200, '11', 'too-large'],
] as const)('releasing a rejected HTTP response closes both streams (%i)', async (statusCode, length, reason) => {
  const res = Object.assign(new Readable({ read() {} }), {
    statusCode,
    headers: { 'content-length': length },
  });
  const req = new PassThrough();
  const request = vi.spyOn(http, 'request').mockImplementation((...args) => {
    const onResponse = args.at(-1) as (response: typeof res) => void;
    queueMicrotask(() => onResponse(res));
    return req as unknown as http.ClientRequest;
  });
  try {
    await expect(pinnedRequest({
      url: 'http://example.test/',
      method: 'GET',
      headers: {},
      records: [],
      timeoutMs: 1000,
      maxBytes: 10,
    })).resolves.toEqual({ ok: false, reason, status: statusCode });
    expect(res.destroyed).toBe(true);
    expect(req.destroyed).toBe(true);
  } finally {
    request.mockRestore();
    res.destroy();
    req.destroy();
  }
});
