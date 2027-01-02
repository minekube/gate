# gate.minekube.com

The docs of Gate have moved to <https://connect.minekube.com/gate/>. Their source is in the
[Connect repository](https://github.com/minekube/connect) under `.web/src/content/docs/gate`.

This folder has the Cloudflare Worker that still answers on `gate.minekube.com`:

| Path | What it is |
| --- | --- |
| `docs/public/` | Files that stay where they are: the install scripts `/install` and `/install.ps1`, logos and pictures |
| `functions/api/` | `/api/extensions` and `/api/go-modules`, which the page [Extensions](https://connect.minekube.com/gate/extensions) shows |
| `redirects.mjs` | The new place of every page of the former docs, answered with a 301 |

The other files in `docs/` are examples and generated API files that the docs show and that links on GitHub lead to. The
Connect repository fetches them with `bun run sync:gate`.

## Work on it

You need Node.js 22+ and pnpm 10.34.5.

```sh
pnpm install
pnpm run dev              # the Worker on your machine
pnpm run lint             # Biome
pnpm run test
pnpm run build            # only functions/, for the Worker
pnpm run check:redirects  # does every target exist on connect.minekube.com?
```

The `web` workflow runs lint, test and build for every change under `.web/`.

## Deployment

The isolated canary uses `wrangler.canary.jsonc` and answers on `gate-docs-canary.minekube.com`, production uses
`wrangler.jsonc` and answers on `gate.minekube.com`. These custom domains are set up in the Cloudflare dashboard. They
are not in the configuration, as Wrangler would need more permissions then, and a deployment without them leaves them as
they are.

`.github/workflows/web-deploy.yml` deploys production after each change of `.web` on master. Run it by hand to deploy a
branch to the canary first. It needs the secret `CLOUDFLARE_API_TOKEN`, an account token with "Individual Workers: Editor"
for only these two Workers, and the variable `CLOUDFLARE_ACCOUNT_ID`.

To deploy from your machine instead, use the pinned Wrangler toolchain. Set
`GITHUB_CACHE_KV_NAMESPACE_ID` to the existing `GITHUB_CACHE` Workers KV
namespace ID in the deployment environment. Before the first uncached API
request, provision the existing GitHub App private key as a secret on each
Worker. GitHub downloads App keys in PKCS#1 format, while the Worker auth
library requires PKCS#8. Convert the key in a private directory, keep both
files outside the repository, and restrict the converted copy to its owner:

```sh console
$ umask 077
$ openssl pkcs8 -topk8 -nocrypt -in github-app-key.pem -out github-app-key-pkcs8.pem
$ chmod 600 github-app-key-pkcs8.pem
$ pnpm exec wrangler secret put GITHUB_APP_PRIVATE_KEY --config wrangler.canary.jsonc < github-app-key-pkcs8.pem
$ pnpm exec wrangler secret put GITHUB_APP_PRIVATE_KEY --config wrangler.jsonc < github-app-key-pkcs8.pem
```

Then run `pnpm run build` followed by
`pnpm run deploy:worker:canary`.
The production command is `pnpm run deploy:worker`.
