import React from 'react'
import { Examples } from '../capability-examples'
import { FlagListRow } from './list-row'
import { FlagDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Flag/List row',
  component: FlagListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="list-row" states={['Off', 'Retired']}
    View={FlagListRow} Detail={FlagDetail} />
)
