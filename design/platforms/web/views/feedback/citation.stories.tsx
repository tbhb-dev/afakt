import React from 'react'
import { Examples } from '../capability-examples'
import { FeedbackCitation } from './citation'
import { FeedbackDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feedback/Citation',
  component: FeedbackCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="citation" states={['Received', 'Addressed']}
    View={FeedbackCitation} Detail={FeedbackDetail} />
)
