import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { PRListRow } from './list-row'
import { PRDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/PR/List row',
  component: PRListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="list-row" View={PRListRow} Detail={PRDetail} />
)
