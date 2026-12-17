import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EpicCitation } from './EpicCitation'
import { EpicDetail } from '../EpicDetail/EpicDetail'

export default {
  title: 'Platforms/Web/Views/Epic/Citation',
  component: EpicCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="citation" states={['Planned', 'Accepted']}
    View={EpicCitation} Detail={EpicDetail} />
)
