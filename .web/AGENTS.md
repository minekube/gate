# Gate Web Docs Agent Notes

These instructions apply to the VitePress documentation under `.web/docs`.

## Navigation

- Keep the top navigation limited to broad entry points. `Bedrock` and `Lite Mode` are acceptable header entries because they are primary user-facing Gate modes.
- Do not add lower-level runtime pages such as `Geyserite` and `Vivianite` to the header. Put them in the Guide sidebar near the related user-facing feature.
- Do not use emoji in sidebar labels, top navigation labels, headings, or other structural navigation text. The docs should read like professional technical documentation.
- Keep sidebar labels short and scannable. Prefer direct nouns such as `Bedrock Support`, `Vivianite`, and `Configuration`.

## Content Shape

- Avoid duplicating setup guidance across Bedrock, Geyserite, Vivianite, compatibility, and multi-version pages.
- Use `guide/bedrock.md` for operator-facing Bedrock setup.
- Geyserite has its own docs at <https://connect.minekube.com/geyserite/>, which describe the program and its plugins. Link there, and keep only what Gate does with it in `guide/bedrock.md`.
- `/geyserlite/` only says that GeyserLite is retired and how to switch.
- Use `guide/compatibility.md` for server implementation compatibility. Its path and title should stay aligned around compatibility.
- Use `guide/multi-version.md` for user-facing Via-powered multi-version setup.
- Vivianite has its own docs at <https://connect.minekube.com/vivianite/>. Link there, and keep only what Gate does with it in `guide/multi-version.md`.
- `/vialite/` only says that ViaLite is retired, how to switch, and what is special about it while it can still be selected.

## Verification

- Run the VitePress build from `.web` before opening a docs PR:

  ```sh
  pnpm build
  ```

- When changing navigation, check the rendered desktop and mobile docs navigation before merging.
