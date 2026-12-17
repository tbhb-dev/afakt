import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RequestListRow } from './RequestListRow'
import { RequestDetail } from '../RequestDetail/RequestDetail'

export default {
  title: 'Platforms/Web/Views/Request/List row',
  component: RequestListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="request" view="list-row" View={RequestListRow} Detail={RequestDetail} />
)
