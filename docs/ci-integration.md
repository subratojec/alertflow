# Review Alertmanager routing changes in CI

Use a version-pinned AlertFlow CLI in your CI job. Releases created via the `release.yml` workflow attach prebuilt `alertflow-<os>-<arch>` binaries and `checksums.txt`. The example below downloads and verifies the Linux amd64 binary from a tagged release (for older tags without release assets, build from source with `go build ./cmd/alertflow`). It assumes your repository keeps `alertmanager.yml` and a nonempty JSON array of synthetic alert-label objects in `sample-alerts.json`.

```yaml
name: Review Alertmanager routing

on:
  pull_request:
    paths:
      - alertmanager.yml
      - sample-alerts.json

permissions:
  contents: read

jobs:
  routing:
    runs-on: ubuntu-latest
    env:
      ALERTFLOW_VERSION: v0.2.1
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - name: Install AlertFlow CLI
        run: |
          mkdir -p "$RUNNER_TEMP/bin"
          base_url="https://github.com/subratojec/alertflow/releases/download/${ALERTFLOW_VERSION}"
          curl -fsSL "${base_url}/alertflow-linux-amd64" -o "$RUNNER_TEMP/bin/alertflow"
          curl -fsSL "${base_url}/checksums.txt" -o "$RUNNER_TEMP/checksums.txt"
          (cd "$RUNNER_TEMP" && grep 'alertflow-linux-amd64$' checksums.txt | sed 's|alertflow-linux-amd64$|bin/alertflow|' | sha256sum -c -)
          chmod +x "$RUNNER_TEMP/bin/alertflow"
          echo "$RUNNER_TEMP/bin" >> "$GITHUB_PATH"
      - name: Validate candidate and show its routing diagram
        run: |
          alertflow check alertmanager.yml --fail-on-warning
          alertflow mermaid alertmanager.yml --markdown > routing.md
          cat routing.md >> "$GITHUB_STEP_SUMMARY"
      - name: Compare with the PR base
        env:
          BASE_SHA: ${{ github.event.pull_request.base.sha }}
        run: |
          git show "$BASE_SHA:alertmanager.yml" > baseline.yml
          alertflow check baseline.yml
          alertflow diff baseline.yml alertmanager.yml \
            --alerts sample-alerts.json \
            --time 2026-10-28T10:00:00Z
```

To move to a newer AlertFlow release, update `ALERTFLOW_VERSION`.

The diagram is shown in the PR's Actions summary without giving a fork build comment-write permission. Keep configuration and sample labels suitable for sharing there. This example expects the config to exist on both branches. For a first introduction, validate and export the new config and omit the comparison until the file exists on the base branch.

- `check --fail-on-warning` fails on warnings (exit code `2`) as well as invalid configuration (exit code `1`).
- `diff` simulates the full `sample-alerts.json` batch together (so `inhibit_rules` regressions are detected), compares each alert's receiver set plus `inhibited` and `muted` states, exits `1` when routing differs, and exits `2` on invalid configs, empty/invalid alert inputs, or malformed timestamps.
- Pass `--time` (RFC3339) to both `diff` and `mermaid --alerts` so `mute_time_intervals` and `active_time_intervals` are evaluated deterministically instead of depending on when CI runs.
