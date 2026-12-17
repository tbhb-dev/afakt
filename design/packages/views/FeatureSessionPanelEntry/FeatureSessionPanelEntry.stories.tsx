import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeatureSessionPanelEntry } from './FeatureSessionPanelEntry'
import { FeatureDetail } from '../FeatureDetail/FeatureDetail'

export default {
  title: 'Platforms/Web/Views/Feature/Session panel entry',
  component: FeatureSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="session-panel-entry" states={['Proposed', 'Delivered']}
    View={FeatureSessionPanelEntry} Detail={FeatureDetail} />
)
