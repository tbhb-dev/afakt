import React from 'react'
import { Examples } from '../capability-examples'
import { FeedbackCard } from './card'
import { FeedbackDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feedback/Card',
  component: FeedbackCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="card" states={['Received', 'Addressed']}
    View={FeedbackCard} Detail={FeedbackDetail} />
)
