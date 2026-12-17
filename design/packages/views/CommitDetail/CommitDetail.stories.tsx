import React from 'react'
import { CommitDetail } from './CommitDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Commit/Detail',
  component: CommitDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="detail" View={CommitDetail} />
)
