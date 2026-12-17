import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ResearchListRow } from './ResearchListRow'
import { ResearchDetail } from '../ResearchDetail/ResearchDetail'

export default {
  title: 'Platforms/Web/Views/Research/List row',
  component: ResearchListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="list-row" View={ResearchListRow} Detail={ResearchDetail} />
)
