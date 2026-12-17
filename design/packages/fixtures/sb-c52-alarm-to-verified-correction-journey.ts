import { disk, history } from './sb-c50-health-management-operator-screens'

export const steps = {
  Alarm: ['Persistence filter passed · 2 of 3', 'Enter Degraded', 'Degraded'],
  Degraded: ['New builds drained', 'Open incident', 'Incident'],
  Incident: ['Incident opened', 'Isolate fault', 'Diagnosis'],
  Diagnosis: ['Staging copy isolated', 'Build and merge fix', 'Merged'],
  Merged: ['Correction merged', 'Check alarm', 'Cleared'],
  Cleared: ['Alarm cleared · Drain remains', 'Review FRACAS record', 'Report'],
  Report: ['Independent verification pending', 'Verify corrective action', 'Verified'],
  Verified: ['Corrective action verified', 'Check exit evidence', 'Nominal'],
  Nominal: ['Drain released · Nominal', 'Start over', 'Alarm'],
  Stuck: ['Stuck correction · Escalated to Alex for triage', 'Start over', 'Alarm'],
} as const
export type Step = keyof typeof steps
export const incidentId = 'INC-72'
export const pr = 'PR #426'
export const clearedAt = '2026-12-14T15:41:00Z'
export const restored = [...history.slice(0, 4), {
  mode: 'Nominal', epoch: 85, at: '2026-12-15T03:44:00Z', owner: 'Supervisor',
  level: 'Act alone', cause: 'Exit evidence · ' + disk.occurrence,
  effect: 'The export probe passed. Fresh disk life measured 42, 43 and 42 min across two clean 60 s intervals. Grants renewed. No holds remain. The supervisor released the epoch 84 drain on worker-b.',
  exit: history[2].exit,
}]

export function incident(diagnosed: boolean) {
  return {
    id: incidentId, title: 'Cache export threatens the journal reserve',
    state: 'Open', watch: true, revision: diagnosed ? 'r2' : 'r1',
    updated: diagnosed ? '2026-12-14T15:26:00Z' : '2026-12-14T15:21:00Z',
    fields: {
      Summary: diagnosed ? 'The reserve check omitted the staging copy.' : 'Disk life fell to 24 min.',
      Impact: 'Degraded · No new builds on worker-b. Independent builds continue.',
      Responder: 'Coord', 'Onset time': disk.samples[1].iso,
      'Next action': diagnosed ? 'Include staging bytes in the reserve check before export.' : 'Replay the export without the staging copy.',
    },
    relationship: disk.occurrence,
    links: [{ label: 'Alarm · ' + disk.occurrence, text: disk.subject + ' · ' + disk.trigger + ' · 2 of 3 samples outside range' }],
    history: diagnosed ? 'Coord isolated the fault by controlled replay.' : 'Coord accepted the incident and linked the alarm.',
    evidence: diagnosed ? 'Replay on ' + disk.heads[2] + ' reproduced the drop. Removing only the staging copy restored 42 min of disk life. Inode use stayed stable.' : 'The receiver recorded one export and one drain receipt.',
  }
}
