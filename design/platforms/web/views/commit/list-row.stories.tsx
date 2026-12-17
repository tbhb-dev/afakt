import React from 'react'
import { CommitListRow } from './list-row'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Commit/List row',
  component: CommitListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="list-row" View={CommitListRow} />
)
