import React from 'react'
import { Examples } from '../capability-examples'
import { FeedbackSessionPanelEntry } from './session-panel-entry'
import { FeedbackDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feedback/Session panel entry',
  component: FeedbackSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="session-panel-entry" states={['Received', 'Addressed']}
    View={FeedbackSessionPanelEntry} Detail={FeedbackDetail} />
)
