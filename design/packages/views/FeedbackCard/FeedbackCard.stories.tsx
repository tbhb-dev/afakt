import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeedbackCard } from './FeedbackCard'
import { FeedbackDetail } from '../FeedbackDetail/FeedbackDetail'

export default {
  title: 'Platforms/Web/Views/Feedback/Card',
  component: FeedbackCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="card" states={['Received', 'Addressed']}
    View={FeedbackCard} Detail={FeedbackDetail} />
)
