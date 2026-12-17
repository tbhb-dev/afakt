import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FlagDetail } from './FlagDetail'

export default {
  title: 'Platforms/Web/Views/Flag/Detail',
  component: FlagDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="detail" states={['Off', 'Retired']}
    View={FlagDetail} Detail={FlagDetail} />
)
