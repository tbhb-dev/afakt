import React from 'react'
import { render } from '@testing-library/react'
import { expect, test } from 'vitest'
import { EvidenceCard } from './EvidenceCard'

test('revision links to the underlying evidence', () => {
  const { getByRole } = render(<EvidenceCard state="Ready" attempt="2026-02-01T00:00:00Z" observed="Ready" revision="r2" source="#feed" />)
  expect(getByRole('link', { name: /r2/ }).getAttribute('href')).toBe('#feed')
})
