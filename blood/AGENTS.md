This is a Blood package (`package.blood` + `.blood` files).
Run `blood guide` for syntax/laws, `blood guide std` for typed stdlib signatures, and `blood guide list` for all topics.
Run `blood check` and `blood test` after edits (both auto-sync disk).

- The Go Gate in the folders above is the reference: same config, API, metrics and behavior. `NOTICE` names the commit this port started from.
- Blood makes breaking changes and only fixes its newest release. Its version is in `Dockerfile`, `../.github/actions/blood/action.yml`, `README.md` and `package.lock` (`blood pkg update`); change all of them together, and soon after a security advisory.
- `tests/e2e/run.sh` describes the end-to-end suites. `paper*`, `via` and `bedrock` need real servers and do not run in CI, so run them by hand for changes there.
- `VERSION` in `apps/gate/cli.blood` is written by Release Please.
