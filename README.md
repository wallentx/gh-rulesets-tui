# gh-rulesets-tui

Browse, compare, create, and edit GitHub rulesets from the terminal. Pin a policy in one repository, organization, or enterprise and compare it with a policy in another.

![Demo of selecting two rulesets, comparing policies, and reviewing an edit](docs/assets/demo.gif)

## Quick start

From this checkout, run the following with Go, Make, Bash, and [GitHub CLI](https://cli.github.com/) installed. Use an up-to-date Go toolchain. CI uses Go 1.27.5.

```sh
./install.sh
gh rulesets-tui --demo
```

The installer builds the extension and links this checkout to `gh`. Run `make build` after local changes. For an unregistered, offline trial, run `go run ./cmd/gh-rulesets-tui --demo`.

**Try a comparison in 10 seconds.** Press `Space` to pin **Protect main**, move down to **Release branches**, and press `c`. Press `Esc` to return. Demo changes stay in memory until you quit.

## Open a live scope

Use `gh auth status` to check the active account. Live mode runs [`gh api`](https://cli.github.com/manual/gh_api) with that account. Use a version that supports `--paginate --slurp`.

```sh
gh rulesets-tui                       # Current checkout or GH_REPO
gh rulesets-tui -R OWNER/REPO         # Also accepts --repo
gh rulesets-tui --org ORGANIZATION
gh rulesets-tui --enterprise SLUG
GH_HOST=github.example.com gh rulesets-tui -R OWNER/REPO
```

Press `s` to switch without restarting. Enter `owner/repo`, `org:name`, or `enterprise:slug`. Press `Tab` to cycle through recent scopes. In demo mode the sample scopes are `orbit/atlas`, `org:orbit`, and `enterprise:northstar`.

| Task | Keys |
| --- | --- |
| Browse | `↑↓` or `j/k` move · `/` filter · `Enter` inspect · `v` JSON |
| Navigate | `s` scope · `o` open inherited policy at source · `r` refresh |
| Reports | `m` matching repositories · `i` rule insights · `Enter` drill down |
| Compare | `Space` pin or unpin · `c` compare · `Esc` back |
| Change | `n` new · `e` edit · `Ctrl+E` advanced JSON · `Ctrl+S` review |
| Help | `?` all shortcuts · `q` quit from the list |

The preview opens beside the list from 76 columns wide. On smaller terminals, press `Enter` for the full policy. Scrolling waits briefly before fetching details, and revisiting a loaded policy uses the session cache. Refreshing or changing scopes clears the cache and preserves your pinned snapshot.

## Find matching repositories and inspect pushes

Try `gh rulesets-tui --demo --org orbit` with **Signed commits** selected.

1. Press `m` to see the repositories targeted by the policy. Each match shows the actual values that satisfied the filters. For example, `orbit/atlas` matches on `tier = critical` and `visibility = private`. Its `active` lifecycle avoids the `retired` exclusion.
2. Press `/` to narrow the list by repository name, then `Enter` to accept. Press `Enter` on a repository to open its rule insights. You can also press `i` from the browser or policy view to see insights for the current scope. At enterprise scope, choose an organization first.
3. Press `Enter` on a push to see the individual rules, their sources, enforcement modes, and any reasons GitHub provides. A push can pass while a rule in evaluate mode fails.
4. Use `t` to cycle through hour, day, week, and month. Use `n` and `p` to change pages. Press `f` to focus the current page on the selected ruleset. Press `Esc` to return without reloading the previous report.

**Matching** is a read-only preview of repository targeting at the ruleset's source. It checks visible repositories against names, IDs, and [property filters](https://docs.github.com/en/rest/orgs/custom-properties#list-custom-property-values-for-organization-repositories). Includes must all match and any matching exclusion removes a repository. Branch and tag patterns apply within a repository. The preview does not evaluate a specific push. Press `w` for details when access gaps or unavailable properties make a report incomplete.

**Insights** start with the last week of [repository](https://docs.github.com/en/rest/repos/rule-suites) or [organization](https://docs.github.com/en/rest/orgs/rule-suites) activity. Counts cover the current page of up to 12 pushes. Focusing can fetch up to 12 individual suite details to verify the source ruleset ID. The top-level result still describes the entire push. A ◆ identifies the selected ruleset in the detail view.

## Review a change

1. Press `n` for a disabled default-branch policy or `e` for an existing policy. Inherited policies are read-only until opened at their source with `o`.
2. Use `Tab` to move and the arrow keys to change choices. Separate ref, repository, and organization patterns with spaces. Check the `~ALL` defaults carefully before activating a policy.
3. Press `Ctrl+S` to review. For push or repository targets, custom conditions, bypass actors, checks, and advanced parameters, use `Ctrl+E` to edit the full writable JSON. Saving and closing the editor opens review.
4. Check the destination and diff. Press `y` to apply. Press `Esc` to revise, then `Esc` again to discard.

The editor uses `GH_EDITOR`, `VISUAL`, or `EDITOR`, in that order, with `vi` or Windows Notepad as fallback. Use a blocking command such as `GH_EDITOR="code --wait"`. A private temporary directory holds the draft while the editor runs.

To clear all bypass actors, set `"bypass_actors": []` explicitly. Keep the field if it was present in the original JSON. The review shows the full destination in the scrollable diff and requires a terminal of at least 32×10 to confirm.

Before updating, the extension fetches the policy again and stops if the writable fields changed. This check leaves a small window for concurrent changes before GitHub processes the update. If a write times out, refresh to check the result before retrying.

## GitHub access

- [Repository rulesets](https://docs.github.com/en/rest/repos/rules) include applicable parent policies. [Organization rulesets](https://docs.github.com/en/rest/orgs/rules) require access to that organization’s ruleset API.
- Enterprise listing uses the GraphQL `Enterprise.rulesets` connection. A classic token may need `admin:enterprise`. Details and writes use the [enterprise rules REST API](https://docs.github.com/en/enterprise-cloud@latest/rest/enterprise-admin/rules). Availability depends on your GitHub plan, server version, and permissions.
- GitHub can omit bypass actors for readers. The app preserves omission and compares only visible, writable fields. Comparisons ignore response metadata and the ordering of rules and bypass actors. GitHub validates plan-specific settings on save.

## Development

```sh
make help
make fix
make check
make full-check
```

The entry point is in `cmd/gh-rulesets-tui`. Packages under `internal/` separate CLI setup, API access, policy validation and diffs, the guided form, terminal rendering, and demo data. Tests use an offline substitute for `gh`.

`make check` runs the CI gate, including formatting, module checks, static analysis, tests, race detection where supported, and a build. `make full-check` adds gosec and govulncheck. Android skips the race detector. Missing analysis tools install under `.tools/bin`.

The [release workflow](.github/workflows/release.yml) runs when a release is published. To run it manually, select the same existing tag for the workflow ref and the version, as in `gh workflow run release.yml --ref v0.1.0 -f version=v0.1.0`. The workflow verifies that the tag points to the commit used for both the build and its provenance attestation.

Release builds cover Linux, macOS, and Windows on AMD64 and ARM64, plus Android ARM64. After the first binary release, install from GitHub with `gh extension install wallentx/gh-rulesets-tui`.
