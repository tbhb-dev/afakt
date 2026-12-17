import React from 'react'
import { CommitDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Commit/Detail',
  component: CommitDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="detail" View={CommitDetail} />
)
