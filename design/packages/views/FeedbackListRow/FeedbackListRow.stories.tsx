import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeedbackListRow } from './FeedbackListRow'
import { FeedbackDetail } from '../FeedbackDetail/FeedbackDetail'

export default {
  title: 'Platforms/Web/Views/Feedback/List row',
  component: FeedbackListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="list-row" states={['Received', 'Addressed']}
    View={FeedbackListRow} Detail={FeedbackDetail} />
)
