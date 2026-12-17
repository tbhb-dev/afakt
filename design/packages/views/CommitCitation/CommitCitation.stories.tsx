import React from 'react'
import { CommitCitation } from './CommitCitation'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Commit/Citation',
  component: CommitCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="citation" View={CommitCitation} />
)
