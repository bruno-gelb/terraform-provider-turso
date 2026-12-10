# Contributing

Thanks for wanting to help. Bug reports, questions and pull requests are all welcome: open an issue first for
anything bigger than a small fix, so we can agree on the shape before you write the code.

How to build, test and read the code is in [README.md](README.md#development); releases are in
[RELEASING.md](RELEASING.md).

## Issues

Each issue starts with an **Impact** section (**High**, **Medium** or **Low**, who it affects and how), then
**Details**; the [issue template](.github/ISSUE_TEMPLATE/issue.md) starts new issues with both. Two labels sort them:
`impact: high`, `medium` or `low`, matching the Impact section, and `effort: high`, `medium` or `low`, a rough guess:
a sitting or two for low, a few days for medium, a week or more, or big unknowns, for high. High impact with low
effort goes first. Don't worry about the labels in an issue you open: a maintainer sets them.

## Branches: trunk-based development

The repository follows [trunk-based development](https://trunkbaseddevelopment.com/):

- `main` is the trunk, and it's always releasable: every commit on it builds and passes the checks below.
- Work happens in small steps on short-lived branches, a day or two at most, merged into `main` through a pull
  request. No long-lived feature, develop or release branches.
- Unfinished work lands hidden rather than waiting on a branch: an attribute that isn't in the schema yet, a resource
  that isn't registered in the provider yet.
- Releases are tags on `main` (`v0.2.0`). A bug in a release is fixed on `main` and released as a new version; a
  published version is never changed.
- `main` is protected: every change reaches it through a pull request whose checks pass, merged with "Squash and
  merge" so the history stays linear, one commit per pull request. No force-pushes, no deleting `main`. The
  maintainer can bypass this in an emergency; GitHub logs it.

## Commit messages

Follow [How to Write a Git Commit Message](https://cbea.ms/git-commit/). Its seven rules, in short:

1. Separate the subject from the body with a blank line.
2. Keep the subject to about 50 characters.
3. Capitalize the subject.
4. Don't end the subject with a period.
5. Write the subject in the imperative: "Add group data source", not "Added" or "Adds". It should complete the
   sentence "If applied, this commit will ...".
6. Wrap the body at 72 characters.
7. Use the body to explain what changed and why, not how: the diff shows how.

A one-line commit is fine when the change explains itself. One logical change per commit; squash fix-ups before
merging.

```text
Send size_limit only when it's positive

A database without a limit keeps 0 in the state, and every update sent
it back. Turso refuses 0 ("size limit must be positive"), so changing
any other setting failed.
```

## Checks

CI runs these on every push and pull request (`.github/workflows/test.yml`), and a pull request can't merge until
they pass. Run them locally first with `make check`:

| What | Command | Like in Python |
|---|---|---|
| Type check: compile everything, tests included, and run `go vet` | `make vet` | `ty check` |
| Lint | `make lint` (golangci-lint) | `ruff check` |
| Formatting | `make fmt-check` (`gofmt` and `goimports`; `make fmt` fixes it) | `ruff format --check` |
| Unit tests | `make test` | `pytest` |
| Generated docs are up to date | `make generate`, then no diff | |

Go's compiler is the type checker, so there's no separate tool like ty: code with a type error doesn't build. `go vet`
adds the checks the compiler leaves out, such as a `Printf` format that doesn't match its arguments.

After every push to `main` that passes, a Badges job runs the unit tests once more with coverage and writes the
README's "unit tests" and "coverage" badges to the `badges` branch (two shields.io files, force-pushed each time).
Don't base anything on that branch.

The acceptance tests against real Turso (`make testacc`) need an account and don't run on pull requests; a maintainer
runs them before a release.

## Code style

- Keep the code plain and commented: say why, not what. Someone new to Go should be able to follow it.
- Each change to a schema, example or template needs `make generate`; commit the regenerated `docs/` with it.
- Add a line to [CHANGELOG.md](CHANGELOG.md) for anything a user would notice, under an `Unreleased` heading at the
  top (start one if the top section is already a release).
- When the real API behaves differently from the fake one (`internal/turso/tursotest`), fix the fake as well, and add
  a unit test that would have caught it.
