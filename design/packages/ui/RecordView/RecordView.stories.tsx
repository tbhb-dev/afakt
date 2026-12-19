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
