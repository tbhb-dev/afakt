import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { ImprovementCitation } from './ImprovementCitation'
import { ImprovementDetail } from '../ImprovementDetail/ImprovementDetail'

export default {
  title: 'Platforms/Web/Views/Improvement/Citation',
  component: ImprovementCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="citation" states={['Nominated', 'Verified']}
    View={ImprovementCitation} Detail={ImprovementDetail} />
)
