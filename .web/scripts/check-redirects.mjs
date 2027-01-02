// Looks whether every page that redirects.mjs leads to exists.
//
//   node scripts/check-redirects.mjs                                 asks https://connect.minekube.com
//   node scripts/check-redirects.mjs https://connect-docs-canary...  asks another deployment of it
//   node scripts/check-redirects.mjs ../../connect/.web/dist         looks into a build of it
import { statSync } from 'node:fs';
import { join } from 'node:path';
import { redirects } from '../redirects.mjs';

const where = process.argv[2] ?? 'https://connect.minekube.com';
const inBuild = (path) =>
  [path, `${path}.html`, `${path}index.html`].some(
    (file) => !file.endsWith('/') && statSync(join(where, file), { throwIfNoEntry: false })?.isFile()
  );
// a page that only redirects again is a mistake too, one step should be enough
const onServer = async (path) =>
  (await fetch(new URL(path, where), { redirect: 'manual' })).status === 200;
const exists = where.startsWith('http') ? onServer : inBuild;

const paths = new Set([...redirects.values()].map((url) => new URL(url).pathname));
const found = await Promise.all([...paths].map(async (path) => [path, await exists(path)]));
const missing = found.filter(([, ok]) => !ok).map(([path]) => path);
if (missing.length > 0) {
  console.error(`Not in ${where}:\n${missing.join('\n')}`);
  process.exitCode = 1;
} else {
  console.log(`All ${paths.size} targets of ${redirects.size} redirects exist in ${where}.`);
}
