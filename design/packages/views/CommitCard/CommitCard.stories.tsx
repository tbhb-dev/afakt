import React from 'react'
import { CommitCard } from './CommitCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Commit/Card',
  component: CommitCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="card" View={CommitCard} />
)
