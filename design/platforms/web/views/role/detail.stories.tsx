import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoleDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Role/Detail',
  component: RoleDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="detail" View={RoleDetail} Detail={RoleDetail} />
)
