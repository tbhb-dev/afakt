import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ResearchCitation } from './ResearchCitation'
import { ResearchDetail } from '../ResearchDetail/ResearchDetail'

export default {
  title: 'Platforms/Web/Views/Research/Citation',
  component: ResearchCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="citation" View={ResearchCitation} Detail={ResearchDetail} />
)
