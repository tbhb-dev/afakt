import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RepositoryCard } from './RepositoryCard'
import { RepositoryDetail } from '../RepositoryDetail/RepositoryDetail'

export default {
  title: 'Platforms/Web/Views/Repository/Card',
  component: RepositoryCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="card" View={RepositoryCard} Detail={RepositoryDetail} />
)
