import React from 'react'
import { CommitListRow } from './CommitListRow'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Commit/List row',
  component: CommitListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="list-row" View={CommitListRow} />
)
