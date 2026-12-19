import React from 'react'
import { Combobox } from './Combobox'

export default { tags: ['experimental'], title: 'Components/Combobox', component: Combobox }

export const Default = () => <Combobox label="Repository" options={['afakt', 'afakt-docs']} required />
