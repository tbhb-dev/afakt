import type { Evidence } from '../../platforms/web/views/object-view'
import { sample } from './times'

export const run: Evidence = {
  kind: 'Run',
  id: 'flight-284',
  title: 'Replay coastal route',
  revision: 7,
  state: 'Waiting for review',
  mark: 'Decision',
  values: { Host: 'north', Stage: 'Verify' },
  relation: 'Flight controls · Increase turn radius',
  history: 'Replay passed on north',
  updated: sample.lastGood,
}
export const jobs = [
  ['Coastal replay', 'north', 'Running'],
  ['Crosswind check', 'south', 'Queued'],
  ['Heading calibration', 'north', 'Queued'],
  ['Beacon sweep', 'east', 'Complete'],
]
export const tasks = [
  ['Tune turn radius', 'Ada', 'Done', 6, 'Winter'],
  ['Check beacon drift', 'Iris', 'Review', 4, 'Winter'],
  ['Archive tracks', 'Ada', 'Done', 0, 'Winter'],
  ['Replay night route', 'Iris', 'Ready', null, 'Spring'],
  ['Map ice boundary', 'Ada', 'Ready', null, 'Spring'],
] as const
export const requests = [
  [
    'Publish route atlas',
    'Iris',
    '10 min',
    'Publish the signed map to staging',
    'Compare the map digest',
    'Restore the previous atlas',
    '12 routes matched',
  ],
  [
    'Extend replay window',
    'Jules',
    '20 min',
    'Keep replay logs for seven days',
    'Read the retention rule',
    'Restore one day',
    'Storage stays below quota',
  ],
  [
    'Promote flight controls',
    'Ada',
    '30 min',
    'Deploy the candidate to staging',
    'Run the smoke test',
    'Restore the stable build',
    'All checks passed',
  ],
]
export const areas = {
  Products: [
    'Catalog',
    'Components',
    'Environments',
    'Releases',
    'Health',
    'Roadmap',
  ],
  Intent: ['New intent', 'Sessions'],
  Planning: ['Initiatives', 'Cycles', 'Boards', 'Issues'],
  Factory: [
    'Overview',
    'Active alarms',
    'Decisions',
    'Loops',
    'History',
    'Proof',
  ],
  Insights: ['Dashboards', 'Objectives', 'Cost'],
  Knowledge: ['Decisions', 'Standards', 'Runbooks', 'Glossary'],
  Platform: ['Hosts', 'Deployments', 'Settings', 'Access', 'Administration'],
}
