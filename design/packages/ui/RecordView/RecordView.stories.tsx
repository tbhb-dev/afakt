import React from 'react'
import { SbC09PatternsRun as run } from '@afakt/fixtures'
import { RecordView } from './RecordView'

export default { title: 'Components/Record view', component: RecordView }

export const Card = () => (
  <RecordView record={run} layout="card" label="Run" fields={Object.keys(run.values)} className="run-card" />
)
