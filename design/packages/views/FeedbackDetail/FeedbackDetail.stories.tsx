import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeedbackDetail } from './FeedbackDetail'

export default {
  title: 'Platforms/Web/Views/Feedback/Detail',
  component: FeedbackDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="detail" states={['Received', 'Addressed']}
    View={FeedbackDetail} Detail={FeedbackDetail} />
)
