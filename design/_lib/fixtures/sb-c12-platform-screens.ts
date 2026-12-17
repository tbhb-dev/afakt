import type { Evidence } from '../../platforms/web/views/object-view'

export const sampled = '2026-12-14T15:26:12Z'
const applied = '2026-12-14T15:22:09Z'
export const environment: Evidence = {
  kind: 'Environment', id: 'prod-east', title: 'Production', revision: 48,
  state: 'Live', mark: 'Routine', values: { region: 'us-east-1' },
  relation: 'Sky Route', history: 'Delivery manifest updated', updated: sampled,
}

type Item = {
  name: string
  owner: string
  state: string
  reading: string
  facts: Record<string, string | number>
  attention?: boolean
  resources?: number
  wait?: number
}
type Display = {
  group: string
  empty: string
  action: string
  effect: string
  rows: Item[]
}

export function displays(busy: boolean): Record<string, Display> {
  const services = [
    ['Compute', 'Runtime', 'Hosts and runner pools', 2],
    ['Workflow engine', 'Runtime', 'Queues and worker leases', 2],
    ['Identity', 'Security', 'Workload accounts', 2],
    ['Telemetry', 'Reliability', 'Service targets', 3],
    ['Delivery', 'Release', 'Deployed components', 2],
    ['Configuration', 'Runtime', 'Live overrides', 2],
    ['Administration', 'Security', 'Policies and roles', 4],
  ] as const
  const hosts = ['mac-east-04', 'mac-east-05'].map((name, i) => {
    const full = busy && i === 0
    return {
      name, owner: 'Runtime', attention: full, state: full ? 'Full' : 'Ready',
      reading: full ? '4 / 4 slots' : i ? '1 / 4 slots' : '2 / 4 slots',
      facts: { Pool: 'Compute · macOS arm64', 'Free slots': full ? 0 : i ? 3 : 2,
        'Current work': i ? 'Sign desktop bundle' : 'Build desktop client',
        Holds: 'None', Heartbeat: sampled, 'Runner revision': 'r48' },
    }
  })
  return {
    overview: {
      group: 'Services', empty: 'No services registered. Connect a service to start collecting samples.',
      action: 'Inspect service', effect: 'Open the service inventory for this environment.',
      rows: services.map(([name, owner, reading, resources], i) => ({
        name, owner, reading, resources, attention: busy && i < 2,
        state: busy && i < 2 ? 'Watch' : 'Ready',
        facts: { Coverage: reading, Resources: resources, Unknown: 0, 'Last sample': sampled,
          Observation: busy && i < 2 ? 'Desktop builds are waiting for a compatible worker.' : 'All resources reporting.' },
      })),
    },
    console: {
      group: 'Compute · Hosts', empty: 'No hosts registered in this pool. Register a runner to see its heartbeat.',
      action: 'Drain host', effect: 'Stop new assignments and let existing builds finish.', rows: hosts,
    },
    health: {
      group: 'Queue wait', empty: 'No queue samples yet. Check the worker telemetry connection.',
      action: 'Move queued work', effect: 'Route waiting builds to the standby pool. Active leases stay in place.',
      rows: ['Desktop builds', 'Package signing', 'Linux tests'].map((name, i) => {
        const wait = [busy ? 38 : 8, 5, 3][i]
        return { name, wait, owner: 'Runtime', attention: wait > 15,
          state: wait > 15 ? 'Watch' : 'Normal', reading: wait + ' min / 15 min',
          facts: { 'Free workers': wait > 15 ? 0 : 2, 'Waiting jobs': wait > 15 ? 14 : 1,
            'Sample age': '8 s', Source: 'Worker leases', 'Target · 30 days': '99.9% start within 15 min',
            'Budget burn · 1 h': wait > 15 ? '3.2× · limit 2×' : '0.4× · limit 2×',
            Response: wait > 15 ? 'Check mac-east-04 before routing to standby.' : 'No intervention needed.' } }
      }),
    },
    configuration: {
      group: 'Live overrides', empty: 'No overrides. Runners use the published defaults.',
      action: 'Restore default', effect: 'Remove only this override at r48. Publish the default to both runners.',
      rows: ['build.parallelism', 'cache.readThrough'].map((name, i) => ({
        name, owner: 'Runtime', state: busy && !i ? 'Applying' : 'Applied', attention: busy && !i,
        reading: i ? 'On · r48' : '4 slots · r48',
        facts: { Type: i ? 'Boolean' : 'Integer', Default: i ? 'Off' : '2 slots',
          'Production override': i ? 'On' : '4 slots',
          Evaluation: i ? 'macOS pool matches rule 3 · explicit On' : 'Pool override wins',
          'mac-east-04': busy && !i ? 'r47 · new work blocked' : 'r48', 'Last applied': busy && !i ? '2026-12-14T14:55:00Z' : applied,
          'mac-east-05': 'r48', 'Applied on mac-east-05': applied },
      })),
    },
    credentials: {
      group: 'GitHub accounts', empty: 'No linked accounts. Connect a workload identity to check access.',
      action: 'Rotate credential', effect: 'Verify a replacement with the linked workflow before retiring the current token.',
      rows: ['build-reader', 'release-publisher'].map((name, i) => ({
        name, owner: 'Security', attention: busy && !i, state: busy && !i ? 'Denied' : 'Valid',
        reading: i ? 'app-8231' : 'app-7914',
        facts: { Expiry: '2026-12-14T16:10:00Z', Provider: 'GitHub App · installation token',
          Workflow: i ? 'Publish release' : 'Fetch source', Authentication: 'Passed · identity verified',
          Authorization: busy && !i ? 'Contents read denied · review repository grant' : i ? 'Releases write allowed' : 'Contents read allowed',
          Issued: '2026-12-14T15:10:00Z', 'Last successful use': applied, 'Last check': sampled },
      })),
    },
    deployments: {
      group: 'Rollout targets', empty: 'No releases yet. Select a passing build to preview its rollout.',
      action: 'Promote build', effect: 'Advance the verified canary to the stable pool. Keep the prior artifact for rollback.',
      rows: ['Stable pool', 'Canary'].map((name, i) => ({
        name, owner: 'Release', attention: busy && !i, state: busy && !i ? 'Held' : 'Verified',
        reading: busy && !i ? 'v2.8.3' : 'v2.8.4',
        facts: { Component: 'Runner API', 'Requested · v2.8.4': 'sha256:7baf311c…c021',
          Observed: busy && !i ? 'sha256:38de674a…f891' : 'sha256:7baf311c…c021',
          Replicas: i ? 1 : 6, Unknown: 0, 'Passing commit': 'c931efa · manifest r48',
          Workflow: 'Deploy runner API', 'Budget burn · 1 h': busy ? '3.2× · limit 2×' : '0.4× · limit 2×',
          Gate: busy ? 'Workflow holds promotion until burn falls below 2×.' : 'Passed · rollout complete' },
      })),
    },
    settings: {
      group: 'Effective access', empty: 'No grants in this scope. Select a workspace member to inspect inherited roles.',
      action: 'Grant temporary access', effect: 'Allow this subject to promote the runner API for one hour. Log the decision under release policy r12.',
      rows: ['Mira Patel', 'release-publisher'].map((name, i) => ({
        name, owner: 'Security', attention: busy && !i, state: busy && !i ? 'Pending' : 'Allowed',
        reading: i ? 'Agent' : 'Person',
        facts: { Action: 'Promote runner API', Decision: busy && !i ? 'Denied until independent approval' : 'Allowed',
          Policy: 'Release policy r12', 'Direct grants': i ? 'Signed builds only' : 'None',
          'Inherited role': i ? 'Publisher' : busy ? 'Observer' : 'Release manager',
          Restriction: 'No self-approval', 'Audit event': busy && !i ? 'Mira Patel requested access for a hotfix' : 'Ada Chen verified membership',
          Recorded: applied, 'Request expires': '2026-12-14T16:22:09Z' },
      })),
    },
  }
}

export const titles = {
  overview: 'Environment overview',
  console: 'Resource console',
  health: 'Health and capacity',
  configuration: 'Configuration and flags',
  credentials: 'Credentials and access',
  deployments: 'Deployments',
  settings: 'Settings and access',
}
export type Page = keyof typeof titles
export const destinations: Page[] = ['console', 'health', 'credentials', 'health', 'deployments', 'configuration', 'settings']
