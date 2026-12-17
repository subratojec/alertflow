# Review Alertmanager routing changes in CI

Use a version-pinned AlertFlow CLI in your CI job. Prebuilt CLI binaries are not published yet, so this example builds the CLI from the `v0.2.0` tag with Go. It assumes your repository keeps `alertmanager.yml` and a nonempty JSON array of synthetic alert-label objects in `sample-alerts.json`.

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
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - name: Check out the pinned AlertFlow source
        uses: actions/checkout@v4
        with:
          repository: subratojec/alertflow
          ref: v0.2.0
          path: .alertflow-src
      - uses: actions/setup-go@v5
        with:
          go-version-file: .alertflow-src/backend/go.mod
          cache: false
      - name: Build the AlertFlow CLI
        run: |
          mkdir -p "$RUNNER_TEMP/bin"
          (cd .alertflow-src/backend && go build -o "$RUNNER_TEMP/bin/alertflow" ./cmd/alertflow)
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
          jq -e 'type == "array" and length > 0 and all(.[]; type == "object" and length > 0 and all(.[]; type == "string"))' sample-alerts.json > /dev/null
          diff_log="$(mktemp)"
          status=0
          alertflow diff baseline.yml alertmanager.yml --alerts sample-alerts.json > "$diff_log" 2>&1 || status=$?
          cat "$diff_log"
          if grep -q '^Error' "$diff_log"; then exit 1; fi
          exit "$status"
```

To move to a newer AlertFlow release, change `ref` to that tag.

The diagram is shown in the PR's Actions summary without giving a fork build comment-write permission. Keep configuration and sample labels suitable for sharing there. This example expects the config to exist on both branches. For a first introduction, validate and export the new config and omit the comparison until the file exists on the base branch.

`check --fail-on-warning` fails on warnings as well as invalid configuration. `diff` compares the receiver sets for the supplied examples, not every possible alert. Current releases may log a per-alert simulation error without making `diff` exit nonzero, so the example also fails on those diagnostics. Use expected outputs for critical routing cases and add cases when the config changes.
