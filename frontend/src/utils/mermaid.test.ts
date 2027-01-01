import { describe, expect, it } from 'vitest';
import {
  escapeMermaid,
  exportToMermaid,
  exportToMermaidMarkdown,
  exportToMermaidSimulation,
  formatEdgeMatchers,
  sanitizeMermaidId,
  type RouteNodeData,
  type SimulationResult,
} from './mermaid';

const tree: RouteNodeData = {
  id: 'root',
  receiver: 'default',
  group_by: ['alertname', 'cluster'],
  group_wait: '30s',
  children: [
    {
      id: 'root-0',
      matchers: ['severity="critical"'],
      receiver: 'pager',
      continue: true,
      mute_time_intervals: ['weekends'],
    },
    {
      id: 'root-1',
      matchers: ['team="db"', 'env=~"prod|staging"'],
      inherited_receiver: 'default',
      group_by_all: true,
      repeat_interval: '4h',
      active_time_intervals: ['business-hours'],
    },
  ],
};

const simulation = (overrides: Partial<SimulationResult> = {}): SimulationResult => ({
  labels: { alertname: 'HighLatency', severity: 'critical' },
  matched_routes: [
    { route_id: 'root', matched: true },
    { route_id: 'root-0', matched: true, terminal: true },
    { route_id: 'root-1', matched: false },
  ],
  receivers_notified: ['pager'],
  ...overrides,
});

describe('sanitizeMermaidId', () => {
  it('replaces characters that are not valid in Mermaid node ids', () => {
    expect(sanitizeMermaidId('root-0.1 a')).toBe('root_0_1_a');
    expect(sanitizeMermaidId('team_X9')).toBe('team_X9');
  });

  it('falls back to root for an empty id', () => {
    expect(sanitizeMermaidId('')).toBe('root');
  });
});

describe('escapeMermaid', () => {
  it('escapes quotes, ampersands and angle brackets', () => {
    expect(escapeMermaid('a & "b" <c>')).toBe('a &amp; #quot;b#quot; &lt;c&gt;');
  });

  it('collapses newlines into spaces', () => {
    expect(escapeMermaid('line1\nline2\r\nline3')).toBe('line1 line2 line3');
  });

  it('returns an empty string for empty input', () => {
    expect(escapeMermaid('')).toBe('');
  });
});

describe('formatEdgeMatchers', () => {
  it('labels routes without matchers as catch-all', () => {
    expect(formatEdgeMatchers()).toBe('catch-all');
    expect(formatEdgeMatchers([])).toBe('catch-all');
  });

  it('escapes each matcher and joins them with line breaks', () => {
    expect(formatEdgeMatchers(['a="1"', 'b<2'])).toBe('a=#quot;1#quot;<br/>b&lt;2');
  });
});

describe('exportToMermaid', () => {
  it('returns an empty string without a tree', () => {
    expect(exportToMermaid(null)).toBe('');
  });

  it('renders the root route with its default receiver and properties', () => {
    const out = exportToMermaid(tree);

    expect(out.startsWith('flowchart TD\n')).toBe(true);
    expect(out).toContain(
      '    root["<b>ROOT ROUTE</b><br/><i>Default: default</i><br/>Group by: [alertname, cluster]<br/>Wait: 30s"]:::rootNode',
    );
  });

  it('labels child edges with their escaped matchers', () => {
    const out = exportToMermaid(tree);

    expect(out).toContain('    root -->|"severity=#quot;critical#quot;"| root_0');
    expect(out).toContain('    root -->|"team=#quot;db#quot;<br/>env=~#quot;prod|staging#quot;"| root_1');
  });

  it('marks continue routes and lists group, timing and time interval settings', () => {
    const out = exportToMermaid(tree);

    expect(out).toContain('<b>ROUTE (root-0)</b> <span style="#quot;color:#D4A24C;#quot;">[CONTINUE]</span>');
    expect(out).toContain('Mutes: weekends');
    expect(out).toContain('Group by: [ALL]<br/>Repeat: 4h<br/>Active: business-hours');
  });

  it('dispatches leaf routes to their own or inherited receiver', () => {
    const out = exportToMermaid(tree);

    expect(out).toContain('    root_0 ==>|"dispatches to"| rec_pager');
    expect(out).toContain('    root_1 ==>|"dispatches to"| rec_default');
    expect(out).toContain('    rec_pager["🛡️ Receiver: pager"]:::receiverNode');
  });

  it('shows the parent receiver as a fallback when the route has children', () => {
    expect(exportToMermaid(tree)).toContain('    root -.->|"fallback if no children match"| rec_default');
  });

  it('declares each receiver node only once', () => {
    const out = exportToMermaid(tree);

    expect(out.match(/^ {4}rec_default\[/gm)).toHaveLength(1);
  });

  it('marks receivers that are only inherited', () => {
    const out = exportToMermaid({ id: 'root', children: [{ id: 'root-0', inherited_receiver: 'ops' }] });

    expect(out).toContain('rec_ops["🛡️ Receiver: ops (inherited)"]:::receiverNode');
  });

  it('escapes special characters in receiver names and ids', () => {
    const out = exportToMermaid({ id: 'root', receiver: 'team "A" & <B>' });

    expect(out).toContain('<i>Default: team #quot;A#quot; &amp; &lt;B&gt;</i>');
    expect(out).not.toContain('"A"');
  });
});

describe('exportToMermaidSimulation', () => {
  it('falls back to the architecture diagram without a simulation result', () => {
    expect(exportToMermaidSimulation(tree, null)).toBe(exportToMermaid(tree));
    expect(exportToMermaidSimulation(null, simulation())).toBe('');
  });

  it('wraps the diagram in a subgraph with the escaped alert labels', () => {
    const out = exportToMermaidSimulation(tree, simulation({ labels: { msg: 'say "hi"' } }));

    expect(out).toContain('    subgraph Sim ["⚡ Simulation: { msg=#quot;say #quot;hi#quot;#quot; }"]\n');
    expect(out.trimEnd().endsWith('end')).toBe(true);
  });

  it('highlights the matched path, terminal route and notified receiver', () => {
    const out = exportToMermaidSimulation(tree, simulation());

    expect(out).toContain('        root["<b>ROOT ROUTE</b>"]:::matchedNode');
    expect(out).toContain('        root == "severity=#quot;critical#quot;" ==> root_0');
    expect(out).toContain('[TERMINAL MATCH]');
    expect(out).toContain(':::terminalNode');
    expect(out).toContain('        rec_pager["🎯 NOTIFIED: pager"]:::notifiedReceiver');
    expect(out).toContain('        root_0 ==>|"DISPATCH"| rec_pager');
  });

  it('dims branches that did not match', () => {
    const out = exportToMermaidSimulation(tree, simulation());

    expect(out).toContain('        root -. "team=#quot;db#quot;<br/>env=~#quot;prod|staging#quot;" .-> root_1');
    expect(out).toContain('team=#quot;db#quot;, env=~#quot;prod|staging#quot;"]:::dimmedNode');
    expect(out).toContain('        rec_default["🛡️ Receiver: default"]:::dimmedReceiver');
    expect(out).toContain('        root_1 -.-> rec_default');
  });

  it('adds an inhibited badge and suppresses the receiver', () => {
    const out = exportToMermaidSimulation(
      tree,
      simulation({ receivers_notified: [], inhibited: true, inhibited_by: 'alertname="NodeDown"' }),
    );

    expect(out).toContain('<b>[INHIBITED by alertname=#quot;NodeDown#quot;]</b>');
    expect(out).toContain(':::inhibitedNode');
    expect(out).toContain('        rec_pager["🚫 SUPPRESSED: pager"]:::inhibitedReceiver');
    expect(out).toContain('        root_0 -.->|"SUPPRESSED"| rec_pager');
    expect(out).not.toContain('[TERMINAL MATCH]');
  });

  it('uses a generic inhibitor label when none is given', () => {
    const out = exportToMermaidSimulation(tree, simulation({ receivers_notified: [], inhibited: true }));

    expect(out).toContain('<b>[INHIBITED by rule]</b>');
  });

  it('adds a muted badge listing the active mute intervals', () => {
    const out = exportToMermaidSimulation(
      tree,
      simulation({ receivers_notified: [], muted: true, muted_by: ['weekends', 'holidays'] }),
    );

    expect(out).toContain('<b>[MUTED: weekends, holidays]</b>');
    expect(out).toContain(':::mutedNode');
    expect(out).toContain('        rec_pager["⏳ MUTED: pager"]:::mutedReceiver');
    expect(out).toContain('        root_0 -.->|"SUPPRESSED"| rec_pager');
  });

  it('renders per-route mute states without suppressing unmuted branches', () => {
    const out = exportToMermaidSimulation(
      tree,
      simulation({
        matched_routes: [
          { route_id: 'root', matched: true },
          { route_id: 'root-0', matched: true, terminal: true, muted: true, muted_by: ['weekends'] },
          { route_id: 'root-1', matched: true, terminal: true },
        ],
        receivers_notified: ['default'],
        muted: false,
      }),
    );

    expect(out).toContain('<b>[MUTED: weekends]</b>');
    expect(out).toContain('        rec_pager["⏳ MUTED: pager"]:::mutedReceiver');
    expect(out).toContain('        root_0 -.->|"SUPPRESSED"| rec_pager');
    expect(out).toContain('<b>[TERMINAL MATCH]</b>');
    expect(out).toContain('        rec_default["🎯 NOTIFIED: default"]:::notifiedReceiver');
    expect(out).toContain('        root_1 ==>|"DISPATCH"| rec_default');
  });
});

describe('exportToMermaidMarkdown', () => {
  it('wraps the architecture diagram in a mermaid code block', () => {
    expect(exportToMermaidMarkdown(tree)).toBe(`\`\`\`mermaid\n${exportToMermaid(tree)}\`\`\`\n`);
  });

  it('uses the simulation diagram when a result is given', () => {
    const sim = simulation();

    expect(exportToMermaidMarkdown(tree, sim)).toBe(`\`\`\`mermaid\n${exportToMermaidSimulation(tree, sim)}\`\`\`\n`);
  });

  it('returns an empty string without a tree', () => {
    expect(exportToMermaidMarkdown(null)).toBe('');
  });
});
