import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { PRListRow } from './PrListRow'
import { PRDetail } from '../PrDetail/PrDetail'

export default {
  title: 'Platforms/Web/Views/PR/List row',
  component: PRListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="list-row" View={PRListRow} Detail={PRDetail} />
)
