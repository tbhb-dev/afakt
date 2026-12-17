import React from 'react'
import { CommitCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Commit/Card',
  component: CommitCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="card" View={CommitCard} />
)
