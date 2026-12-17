import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoleDetail } from './RoleDetail'

export default {
  title: 'Platforms/Web/Views/Role/Detail',
  component: RoleDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="detail" View={RoleDetail} Detail={RoleDetail} />
)
