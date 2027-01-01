package engine

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEngineValidate(t *testing.T) {
	eng := NewEngine()

	yamlContent := `
route:
  receiver: 'team-X'
receivers:
  - name: 'team-X'
  - name: 'team-Y'
`
	res, err := eng.Validate(yamlContent)
	assert.NoError(t, err)
	if !res.Valid {
		t.Fatalf("Validation failed with errors: %v", res.Errors)
	}
	assert.True(t, res.Valid)

	// team-Y is unreferenced, should produce a warning
	if assert.Len(t, res.Warnings, 1) {
		assert.Contains(t, res.Warnings[0].Message, "team-Y")
	}

	yamlContentTimezone := `
route:
  receiver: 'team-X'
receivers:
  - name: 'team-X'
mute_time_intervals:
  - name: night-shift
    time_intervals:
      - times:
          - start_time: '23:00'
            end_time: '23:59'
        location: 'Asia/Kolkata'
`
	resTZ, errTZ := eng.Validate(yamlContentTimezone)
	assert.NoError(t, errTZ)
	if !resTZ.Valid {
		t.Fatalf("Validation failed with timezone: %v", resTZ.Errors)
	}
	assert.True(t, resTZ.Valid)
}

func TestEngineSimulate(t *testing.T) {
	eng := NewEngine()

	yamlContent := `
route:
  receiver: 'default-receiver'
  routes:
    - matchers:
        - team="frontend"
      receiver: 'frontend-pager'
      continue: true
    - matchers:
        - severity="critical"
      receiver: 'critical-pager'
receivers:
  - name: 'default-receiver'
  - name: 'frontend-pager'
  - name: 'critical-pager'
`
	
	// Test 1: matches only default
	res, err := eng.Simulate(SimulateRequest{
		Config: yamlContent,
		Alerts: []map[string]string{{"alertname": "Test", "team": "backend"}},
	})
	assert.NoError(t, err)
	assert.Contains(t, res.Results[0].ReceiversNotified, "default-receiver")
	assert.NotContains(t, res.Results[0].ReceiversNotified, "frontend-pager")

	// Test 2: matches frontend (continue: true) and then doesn't match critical
	res2, err := eng.Simulate(SimulateRequest{
		Config: yamlContent,
		Alerts: []map[string]string{{"alertname": "Test", "team": "frontend"}},
	})
	assert.NoError(t, err)
	assert.Contains(t, res2.Results[0].ReceiversNotified, "frontend-pager")
}

func TestEngineSimulateInvalidTime(t *testing.T) {
	eng := NewEngine()
	yamlContent := `
route:
  receiver: 'default'
receivers:
  - name: 'default'
`
	_, err := eng.Simulate(SimulateRequest{
		Config: yamlContent,
		Alerts: []map[string]string{{"alertname": "Test"}},
		Time:   "not-a-timestamp",
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "RFC3339")
}

func TestEngineSimulateActiveTimeIntervals(t *testing.T) {
	eng := NewEngine()
	yamlContent := `
route:
  receiver: 'default'
  routes:
    - matchers:
        - team="ops"
      receiver: 'ops-daytime'
      active_time_intervals:
        - business-hours
receivers:
  - name: 'default'
  - name: 'ops-daytime'
time_intervals:
  - name: business-hours
    time_intervals:
      - times:
          - start_time: '09:00'
            end_time: '17:00'
        weekdays: ['monday:friday']
`
	// Wednesday 10:00 UTC -> active
	activeRes, err := eng.Simulate(SimulateRequest{
		Config: yamlContent,
		Alerts: []map[string]string{{"alertname": "DiskFull", "team": "ops"}},
		Time:   "2026-10-28T10:00:00Z",
	})
	assert.NoError(t, err)
	assert.Equal(t, []string{"ops-daytime"}, activeRes.Results[0].ReceiversNotified)
	assert.False(t, activeRes.Results[0].Muted)

	// Wednesday 22:00 UTC -> outside active_time_intervals -> muted
	inactiveRes, err := eng.Simulate(SimulateRequest{
		Config: yamlContent,
		Alerts: []map[string]string{{"alertname": "DiskFull", "team": "ops"}},
		Time:   "2026-10-28T22:00:00Z",
	})
	assert.NoError(t, err)
	assert.Empty(t, inactiveRes.Results[0].ReceiversNotified)
	assert.True(t, inactiveRes.Results[0].Muted)
	assert.Equal(t, []string{"business-hours (inactive)"}, inactiveRes.Results[0].MutedBy)
}

func TestEngineSimulatePartialMuteWithContinue(t *testing.T) {
	eng := NewEngine()
	yamlContent := `
route:
  receiver: 'default'
  routes:
    - matchers:
        - severity="critical"
      receiver: 'slack-dev'
      continue: true
      mute_time_intervals:
        - off-hours
    - matchers:
        - severity="critical"
      receiver: 'pagerduty-oncall'
receivers:
  - name: 'default'
  - name: 'slack-dev'
  - name: 'pagerduty-oncall'
time_intervals:
  - name: off-hours
    time_intervals:
      - times:
          - start_time: '20:00'
            end_time: '23:59'
`
	// 21:00 UTC -> slack-dev is muted, pagerduty-oncall MUST still fire
	res, err := eng.Simulate(SimulateRequest{
		Config: yamlContent,
		Alerts: []map[string]string{{"alertname": "Outage", "severity": "critical"}},
		Time:   "2026-10-28T21:00:00Z",
	})
	assert.NoError(t, err)
	r := res.Results[0]
	assert.Equal(t, []string{"pagerduty-oncall"}, r.ReceiversNotified)
	assert.False(t, r.Muted)

	var foundMuted, foundActive bool
	for _, m := range r.MatchedRoutes {
		if m.RouteID == "root-1" {
			foundMuted = m.Terminal && m.Muted
			assert.Equal(t, []string{"off-hours"}, m.MutedBy)
		}
		if m.RouteID == "root-2" {
			foundActive = m.Terminal && !m.Muted
		}
	}
	assert.True(t, foundMuted, "expected root-1 to be marked muted")
	assert.True(t, foundActive, "expected root-2 to remain active")
	assert.Contains(t, r.Explanation, "Muted routes:")
}
