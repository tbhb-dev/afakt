import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ResearchListRow } from './list-row'
import { ResearchDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Research/List row',
  component: ResearchListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="list-row" View={ResearchListRow} Detail={ResearchDetail} />
)
