import React from 'react'
import { Examples } from '../capability-examples'
import { FeatureSessionPanelEntry } from './session-panel-entry'
import { FeatureDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feature/Session panel entry',
  component: FeatureSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="session-panel-entry" states={['Proposed', 'Delivered']}
    View={FeatureSessionPanelEntry} Detail={FeatureDetail} />
)
