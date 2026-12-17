import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ResearchDetail } from './ResearchDetail'

export default {
  title: 'Platforms/Web/Views/Research/Detail',
  component: ResearchDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="detail" View={ResearchDetail} Detail={ResearchDetail} />
)
