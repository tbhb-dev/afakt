import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RepositoryListRow } from './list-row'
import { RepositoryDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Repository/List row',
  component: RepositoryListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="repository" view="list-row" View={RepositoryListRow} Detail={RepositoryDetail} />
)
