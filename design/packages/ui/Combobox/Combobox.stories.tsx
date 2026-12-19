import React from 'react'
import { Combobox } from './Combobox'

export default { tags: ['draft'], title: 'Components/Combobox', component: Combobox }

export const Default = () => <Combobox label="Repository" options={['afakt', 'afakt-docs']} required />
