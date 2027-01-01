# Gate Web Agent Notes

- The docs of Gate are not here. They are at <https://connect.minekube.com/gate/>, and their source is in the
  [Connect repository](https://github.com/minekube/connect) under `.web/src/content/docs/gate`. Write there, also for a
  change of Gate that needs new docs.
- This folder has the Worker of `gate.minekube.com`. It serves the files that programs fetch (`docs/public`, above all the
  install scripts) and the lists of extensions (`functions/api`), and leads every page of the former docs to its new
  place (`redirects.mjs`). Old links are in config files, blog posts and videos: a redirect is never removed.
- When a page moves in the Connect repository, change its target in `redirects.mjs`. `pnpm run check:redirects` asks the
  site whether every target exists.
- `docs/developers`, `docs/guide/otel` and the config templates of the repository are shown in the docs. The Connect
  repository fetches them every day (`bun run sync:gate` there), so keep their paths. `docs/developers/api/gen` is made
  by `buf generate` in the root of this repository, never edit it by hand.
