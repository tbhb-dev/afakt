import React from 'react'
import { Examples } from '../capability-examples'
import { FeedbackDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feedback/Detail',
  component: FeedbackDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="detail" states={['Received', 'Addressed']}
    View={FeedbackDetail} Detail={FeedbackDetail} />
)
