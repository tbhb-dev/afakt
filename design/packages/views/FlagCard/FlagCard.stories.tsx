import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FlagCard } from './FlagCard'
import { FlagDetail } from '../FlagDetail/FlagDetail'

export default {
  title: 'Platforms/Web/Views/Flag/Card',
  component: FlagCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="card" states={['Off', 'Retired']}
    View={FlagCard} Detail={FlagDetail} />
)
