import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RepositoryCitation } from './citation'
import { RepositoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Repository/Citation',
  component: RepositoryCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="citation" View={RepositoryCitation} Detail={RepositoryDetail} />
)
