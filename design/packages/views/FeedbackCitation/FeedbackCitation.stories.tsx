import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeedbackCitation } from './FeedbackCitation'
import { FeedbackDetail } from '../FeedbackDetail/FeedbackDetail'

export default {
  title: 'Platforms/Web/Views/Feedback/Citation',
  component: FeedbackCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="citation" states={['Received', 'Addressed']}
    View={FeedbackCitation} Detail={FeedbackDetail} />
)
