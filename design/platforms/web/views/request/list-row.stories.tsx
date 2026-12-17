import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RequestListRow } from './list-row'
import { RequestDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Request/List row',
  component: RequestListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="list-row" View={RequestListRow} Detail={RequestDetail} />
)
