# Review Alertmanager routing changes in CI

Use a reviewed, version-pinned AlertFlow binary in your CI job. This example assumes it is already on `PATH` and your repository keeps `alertmanager.yml` and a nonempty JSON array of synthetic alert-label objects in `sample-alerts.json`.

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
      # Install your pinned AlertFlow version before the steps below.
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

The diagram is shown in the PR's Actions summary without giving a fork build comment-write permission. Keep configuration and sample labels suitable for sharing there. This example expects the config to exist on both branches. For a first introduction, validate and export the new config and omit the comparison until the file exists on the base branch.

`check --fail-on-warning` fails on warnings as well as invalid configuration. `diff` compares the receiver sets for the supplied examples, not every possible alert. Current releases may log a per-alert simulation error without making `diff` exit nonzero, so the example also fails on those diagnostics. Use expected outputs for critical routing cases and add cases when the config changes.
