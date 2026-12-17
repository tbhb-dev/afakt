import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ResearchDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Research/Detail',
  component: ResearchDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="detail" View={ResearchDetail} Detail={ResearchDetail} />
)
