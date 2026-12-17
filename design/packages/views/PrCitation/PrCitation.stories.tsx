import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { PRCitation } from './PrCitation'
import { PRDetail } from '../PrDetail/PrDetail'

export default {
  title: 'Platforms/Web/Views/PR/Citation',
  component: PRCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="citation" View={PRCitation} Detail={PRDetail} />
)
