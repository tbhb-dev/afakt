import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeedbackSessionPanelEntry } from './FeedbackSessionPanelEntry'
import { FeedbackDetail } from '../FeedbackDetail/FeedbackDetail'

export default {
  title: 'Platforms/Web/Views/Feedback/Session panel entry',
  component: FeedbackSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feedback" view="session-panel-entry" states={['Received', 'Addressed']}
    View={FeedbackSessionPanelEntry} Detail={FeedbackDetail} />
)
