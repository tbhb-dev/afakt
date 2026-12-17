import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FlagListRow } from './FlagListRow'
import { FlagDetail } from '../FlagDetail/FlagDetail'

export default {
  title: 'Platforms/Web/Views/Flag/List row',
  component: FlagListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="list-row" states={['Off', 'Retired']}
    View={FlagListRow} Detail={FlagDetail} />
)
