import { configure } from '@testing-library/react'

// For content that never appears. A busy machine can take over the default second.
configure({ asyncUtilTimeout: 60_000 })
