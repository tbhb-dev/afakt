import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RepositoryCitation } from './RepositoryCitation'
import { RepositoryDetail } from '../RepositoryDetail/RepositoryDetail'

export default {
  title: 'Platforms/Web/Views/Repository/Citation',
  component: RepositoryCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="citation" View={RepositoryCitation} Detail={RepositoryDetail} />
)
