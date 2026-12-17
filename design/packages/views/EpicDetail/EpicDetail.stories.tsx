import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EpicDetail } from './EpicDetail'

export default {
  title: 'Platforms/Web/Views/Epic/Detail',
  component: EpicDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="detail" states={['Planned', 'Accepted']}
    View={EpicDetail} Detail={EpicDetail} />
)
