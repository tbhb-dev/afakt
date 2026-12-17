import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FlagCitation } from './FlagCitation'
import { FlagDetail } from '../FlagDetail/FlagDetail'

export default {
  title: 'Platforms/Web/Views/Flag/Citation',
  component: FlagCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="citation" states={['Off', 'Retired']}
    View={FlagCitation} Detail={FlagDetail} />
)
