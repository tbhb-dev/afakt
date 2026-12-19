import React from 'react'
import { NumberInput } from './NumberInput'

export default { tags: ['experimental'], title: 'Components/Number input', component: NumberInput }

export const Default = () => <NumberInput label="Timeout" min={1} max={60} unit="minutes" defaultValue={5} required />
