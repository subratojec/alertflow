package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunDiffCatchesInhibitionRegression(t *testing.T) {
	oldCfg := `
route:
  receiver: 'pager'
receivers:
  - name: 'pager'
inhibit_rules:
  - source_matchers:
      - severity="critical"
    target_matchers:
      - severity="warning"
    equal: ['service']
`
	newCfg := `
route:
  receiver: 'pager'
receivers:
  - name: 'pager'
`
	alerts := []map[string]string{
		{"alertname": "HighErrors", "severity": "critical", "service": "api"},
		{"alertname": "HighErrors", "severity": "warning", "service": "api"},
	}

	diffs, err := runDiff(oldCfg, newCfg, alerts, "")
	require.NoError(t, err)
	require.Len(t, diffs, 1)
	assert.Equal(t, 1, diffs[0].Index)
	assert.True(t, diffs[0].OldInhibited)
	assert.False(t, diffs[0].NewInhibited)
	assert.Empty(t, diffs[0].OldReceivers)
	assert.Equal(t, []string{"pager"}, diffs[0].NewReceivers)
}

func TestRunDiffRespectsDeterministicTime(t *testing.T) {
	oldCfg := `
route:
  receiver: 'pager'
  routes:
    - matchers:
        - alertname="HighLatency"
      receiver: 'pager'
receivers:
  - name: 'pager'
`
	newCfg := `
route:
  receiver: 'pager'
  routes:
    - matchers:
        - alertname="HighLatency"
      receiver: 'pager'
      mute_time_intervals:
        - off-hours
receivers:
  - name: 'pager'
time_intervals:
  - name: off-hours
    time_intervals:
      - times:
          - start_time: '20:00'
            end_time: '23:59'
`
	alerts := []map[string]string{
		{"alertname": "HighLatency"},
	}

	// During active daytime -> no diff
	dayDiffs, err := runDiff(oldCfg, newCfg, alerts, "2026-10-28T10:00:00Z")
	require.NoError(t, err)
	assert.Empty(t, dayDiffs)

	// During off-hours -> muted diff detected
	nightDiffs, err := runDiff(oldCfg, newCfg, alerts, "2026-10-28T21:00:00Z")
	require.NoError(t, err)
	require.Len(t, nightDiffs, 1)
	assert.False(t, nightDiffs[0].OldMuted)
	assert.True(t, nightDiffs[0].NewMuted)
}

func TestRunDiffReturnsErrorOnBadConfigOrTime(t *testing.T) {
	validCfg := `
route:
  receiver: 'pager'
receivers:
  - name: 'pager'
`
	alerts := []map[string]string{{"alertname": "Test"}}

	_, err := runDiff("route: [", validCfg, alerts, "")
	assert.Error(t, err)

	_, err = runDiff(validCfg, validCfg, alerts, "bad-time")
	assert.Error(t, err)

	_, err = runDiff(validCfg, validCfg, nil, "")
	assert.Error(t, err)
}
