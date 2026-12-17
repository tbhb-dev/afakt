import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReleaseCard } from './ReleaseCard'
import { ReleaseDetail } from '../ReleaseDetail/ReleaseDetail'

export default {
  title: 'Platforms/Web/Views/Release/Card',
  component: ReleaseCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="card" View={ReleaseCard} Detail={ReleaseDetail} />
)
