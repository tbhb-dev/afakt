import React from 'react'
import { Multiselect } from './Multiselect'

export default { tags: ['experimental'], title: 'Components/Multiselect', component: Multiselect }

export const Default = () => <Multiselect label="Loops" options={['Review', 'Delivery', 'Observation']} defaultValue={['Review', 'Delivery']} />
