import assert from 'node:assert/strict';
import { readdirSync } from 'node:fs';
import test from 'node:test';
import { redirectOf, redirects } from '../redirects.mjs';

const old = 'https://gate.minekube.com';
const now = 'https://connect.minekube.com';

test('every way to write the address of an old page leads to the new one', () => {
  for (const [page, target] of redirects) {
    const forms = page === '/' ? ['/', '/index.html'] : [page, `${page}/`, `${page}.html`, `${page}/index.html`];
    for (const form of forms) assert.equal(redirectOf(old + form), target, form);
  }
  assert.equal(redirectOf(`${old}/guide/lite?utm_source=x`), `${now}/gate/lite?utm_source=x`);
});

test('files that programs fetch, and the API, stay here', () => {
  const files = readdirSync(new URL('../docs/public/', import.meta.url), { recursive: true });
  for (const needed of ['install', 'install.ps1', 'og-image.png', 'favicon.png', 'k8s.mp3']) {
    assert.ok(files.includes(needed), needed);
  }
  for (const path of [...files, 'api/extensions', 'api/go-modules', 'robots.txt']) {
    assert.equal(redirectOf(`${old}/${path}`), null, path);
  }
});

test('unknown addresses stay a 404, and no address leads to another site', () => {
  for (const path of ['/nope', '/guide/nope', '/install/', '//evil.example/guide', '/guide/../nope', '/constructor', '/__proto__']) {
    assert.equal(redirectOf(old + path), null, path);
  }
  for (const target of redirects.values()) assert.equal(new URL(target).origin, now);
});
