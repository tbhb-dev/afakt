import React from 'react'
import { Examples } from '../capability-examples'
import { FlagCitation } from './citation'
import { FlagDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Flag/Citation',
  component: FlagCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="citation" states={['Off', 'Retired']}
    View={FlagCitation} Detail={FlagDetail} />
)
