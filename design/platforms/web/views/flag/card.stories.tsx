import React from 'react'
import { Examples } from '../capability-examples'
import { FlagCard } from './card'
import { FlagDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Flag/Card',
  component: FlagCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="card" states={['Off', 'Retired']}
    View={FlagCard} Detail={FlagDetail} />
)
