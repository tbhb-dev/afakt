import { expect } from 'storybook/test'
import React from 'react'
import { SbC09PatternsRun as run } from '@afakt/fixtures'
import { RecordView } from './RecordView'

export default { tags: ['experimental'], title: 'Components/Record view', component: RecordView }

const props = { record: run, label: 'Run', fields: Object.keys(run.values) }

export const Card = () => <RecordView {...props} layout="card" className="run-card" />
export const ListRow = () => <RecordView {...props} layout="list-row" className="run-list-row" />
export const Citation = () => <RecordView {...props} layout="citation" className="run-citation" />
export const Detail = () => (
  <RecordView {...props} layout="detail" className="run-detail" action="Approve or reject" role="reviewer" authorized />
)
export const SessionPanelEntry = () => <RecordView {...props} layout="session-panel-entry" className="run-session-panel-entry" />

const unowned = {
  id: 'R1', kind: 'Run', title: 'Release', state: 'Ready', mark: 'Routine' as const,
  values: {}, relation: 'Build', history: 'Started', updated: '2026-02-01T00:00:00Z',
}
export const MissingValue = {
  tags: ['test-case'],
  render: () => <RecordView record={unowned} layout="card" label="Name" fields={['owner']} className="run-card" />,
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Not recorded')).toBeInTheDocument()
    await expect(canvas.getByRole('link', { name: /Release/ })).toBeInTheDocument()
  },
}
