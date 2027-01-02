import { test } from 'node:test';
import assert from 'node:assert/strict';

const id = 'a'.repeat(32);
const endpoint = '/coddy/mobile/archive';
globalThis.document = { documentElement: { lang: 'en' } };
globalThis.window = new EventTarget();
globalThis.location = { protocol: 'http:', hostname: '127.0.0.1' };
globalThis.CustomEvent ??= class CustomEvent extends Event {
  constructor(type, options) {
    super(type, options);
    this.detail = options?.detail;
  }
};
await import('../mobile-ui/mobileArchive.js');

function reply(status, transferId) {
  const event = new Event('coddy:archive-save-result');
  event.detail = { id: transferId, status };
  window.dispatchEvent(event);
}

test('streams bounded chunks and waits for the destination confirmation', async () => {
  const calls = [];
  let transferId;
  globalThis.fetch = async (path, { method, body }) => {
    calls.push([path, method, body?.byteLength]);
    if (method === 'POST') transferId = path.split('?id=')[1];
    return new Response(null, { status: 204 });
  };
  let begin;
  const queued = new Promise(resolve => { begin = resolve; });
  window.prompt = (operation, payload) => {
    assert.equal(operation, 'coddy:archive-save');
    assert.deepEqual(JSON.parse(payload), { id: transferId, filename: 'archive.zip' });
    begin();
    return 'queued';
  };
  let resolved = false;
  const response = new Response(new Uint8Array(300000), { headers: { 'Content-Type': 'application/zip' } });
  const save = window.coddyArchiveSave(response, 'archive.zip', new AbortController().signal).then(() => { resolved = true; });
  await Promise.race([queued, save]);
  assert.equal(resolved, false);
  assert.match(transferId, /^[a-f0-9]{32}$/);
  reply('saved', transferId);
  await save;
  assert.deepEqual(calls, ['POST', 'PUT', 'PUT', 'PATCH'].map((method, i) => [`${endpoint}?id=${transferId}`, method, [undefined, 262144, 37856, undefined][i]]));
});

test('native cancellation rejects with AbortError and releases staging', async () => {
  const methods = [];
  globalThis.fetch = async (_, { method }) => {
    methods.push(method);
    return method === 'POST' ? new Response(id) : new Response(null, { status: 204 });
  };
  window.prompt = (_, payload) => { queueMicrotask(() => reply('cancelled', JSON.parse(payload).id)); return 'queued'; };
  const response = new Response(new Uint8Array(4), { headers: { 'Content-Type': 'application/zip' } });
  await assert.rejects(window.coddyArchiveSave(response, 'archive.zip', new AbortController().signal), { name: 'AbortError' });
  assert.equal(methods.at(-1), 'DELETE');
});

test('drop dispatches the selected File without calling an import endpoint', async () => {
  const calls = [];
  globalThis.fetch = async (path, options) => {
    calls.push([path, options]);
    return new Response('private ZIP bytes', { headers: { 'Content-Type': 'application/zip' } });
  };
  const imported = new Promise(resolve => {
    window.addEventListener('coddy:import-zip', event => { event.preventDefault(); resolve(event.detail); }, { once: true });
  });
  const selection = new CustomEvent('coddy:import-zip-file', { cancelable: true, detail: { id, filename: 'example.zip' } });
  assert.equal(window.dispatchEvent(selection), false, 'native code must retain the drop until the async read');
  const file = await imported;
  assert.ok(file instanceof File);
  assert.equal(file.name, 'example.zip');
  assert.equal(await file.text(), 'private ZIP bytes');
  assert.deepEqual(calls, [[`${endpoint}?drop=${id}`, { credentials: 'same-origin', redirect: 'error' }]]);
});

test('aborting after staging cancels the native handoff', async () => {
  const controller = new AbortController();
  const prompts = [];
  globalThis.fetch = async (_, { method }) => (
    method === 'POST' ? new Response(id) : new Response(null, { status: 204 })
  );
  window.prompt = (operation, payload) => {
    prompts.push([operation, payload]);
    if (operation === 'coddy:archive-save') queueMicrotask(() => controller.abort());
    return 'queued';
  };
  const response = new Response(new Uint8Array(4), { headers: { 'Content-Type': 'application/zip' } });
  await assert.rejects(window.coddyArchiveSave(response, 'archive.zip', controller.signal), { name: 'AbortError' });
  assert.deepEqual(prompts.at(-1), ['coddy:archive-cancel', JSON.parse(prompts[0][1]).id]);
});

test('abort during creation waits for POST then awaits cleanup of the same ID', async () => {
  const controller = new AbortController();
  const calls = [];
  let completeCreation, completeCleanup, startCleanup;
  const cleaning = new Promise(resolve => { startCleanup = resolve; });
  globalThis.fetch = (path, { method, signal }) => {
    calls.push([path, method, signal]);
    if (method === 'POST') return new Promise(resolve => { completeCreation = resolve; });
    assert.equal(method, 'DELETE');
    return new Promise(resolve => { completeCleanup = resolve; startCleanup(); });
  };
  const response = new Response('ZIP', { headers: { 'Content-Type': 'application/zip' } });
  let settled = false;
  const save = window.coddyArchiveSave(response, 'archive.zip', controller.signal).finally(() => { settled = true; });
  const rejection = assert.rejects(save, { name: 'AbortError' });
  assert.match(calls[0][0], /\?id=[a-f0-9]{32}$/);
  assert.equal(calls[0][2], undefined);
  controller.abort();
  assert.equal(calls.length, 1);
  completeCreation(new Response(null, { status: 204 }));
  await Promise.race([cleaning, rejection]);
  assert.deepEqual(calls[1], [calls[0][0], 'DELETE', undefined]);
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(settled, false);
  completeCleanup(new Response(null, { status: 204 }));
  await rejection;
});

test('a second native drop is rejected without consuming its file', async () => {
  const calls = [], alerts = [];
  let complete;
  globalThis.fetch = path => {
    calls.push(path);
    return new Promise(resolve => { complete = resolve; });
  };
  window.alert = text => alerts.push(text);
  const imported = new Promise(resolve => window.addEventListener('coddy:import-zip', event => { event.preventDefault(); resolve(); }, { once: true }));
  window.dispatchEvent(new CustomEvent('coddy:import-zip-file', { detail: { id } }));
  window.dispatchEvent(new CustomEvent('coddy:import-zip-file', { detail: { id: 'b'.repeat(32) } }));
  assert.deepEqual(calls, [`${endpoint}?drop=${id}`]);
  assert.equal(alerts.length, 1);
  complete(new Response('ZIP'));
  await imported;
});

test('a rejected creation does not delete the conflicting transfer', async () => {
  const methods = [];
  globalThis.fetch = async (_, { method }) => {
    methods.push(method);
    return new Response(null, { status: 409 });
  };
  const response = new Response('ZIP', { headers: { 'Content-Type': 'application/zip' } });
  await assert.rejects(window.coddyArchiveSave(response, 'archive.zip', new AbortController().signal), /Could not stage ZIP/);
  assert.deepEqual(methods, ['POST']);
});

test('reports an incompatible build when no archive dialog claims the file', async () => {
  const alerts = [];
  window.alert = text => alerts.push(text);
  globalThis.fetch = async () => new Response('ZIP');
  window.dispatchEvent(new CustomEvent('coddy:import-zip-file', { cancelable: true, detail: { id } }));
  await new Promise(resolve => setImmediate(resolve));
  assert.match(alerts[0] ?? '', /update Coddy/i);
});
