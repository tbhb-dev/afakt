import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ResearchCard } from './ResearchCard'
import { ResearchDetail } from '../ResearchDetail/ResearchDetail'

export default {
  title: 'Platforms/Web/Views/Research/Card',
  component: ResearchCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="card" View={ResearchCard} Detail={ResearchDetail} />
)
