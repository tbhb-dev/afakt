import React from 'react'
import { Examples } from '../capability-examples'
import { FeedbackListRow } from './list-row'
import { FeedbackDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feedback/List row',
  component: FeedbackListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="list-row" states={['Received', 'Addressed']}
    View={FeedbackListRow} Detail={FeedbackDetail} />
)
