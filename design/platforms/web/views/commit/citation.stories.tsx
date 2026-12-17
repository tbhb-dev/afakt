import React from 'react'
import { CommitCitation } from './citation'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Commit/Citation',
  component: CommitCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="commit" layout="citation" View={CommitCitation} />
)
