import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { ImprovementDetail } from './ImprovementDetail'

export default {
  title: 'Platforms/Web/Views/Improvement/Detail',
  component: ImprovementDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="detail" states={['Nominated', 'Verified']}
    View={ImprovementDetail} Detail={ImprovementDetail} />
)
