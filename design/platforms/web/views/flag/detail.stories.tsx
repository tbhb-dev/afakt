import React from 'react'
import { Examples } from '../capability-examples'
import { FlagDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Flag/Detail',
  component: FlagDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="flag" view="detail" states={['Off', 'Retired']}
    View={FlagDetail} Detail={FlagDetail} />
)
