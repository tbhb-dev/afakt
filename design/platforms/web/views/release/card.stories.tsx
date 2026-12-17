import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReleaseCard } from './card'
import { ReleaseDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Release/Card',
  component: ReleaseCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="card" View={ReleaseCard} Detail={ReleaseDetail} />
)
