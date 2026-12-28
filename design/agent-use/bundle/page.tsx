// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A page as the web UI writes one: the base styles, and one component by its own path.
import '@afakt/ui/styles.css'
import { Button } from '@afakt/ui/Button'
import { createRoot } from 'react-dom/client'

createRoot(document.getElementById('root')!).render(<Button>Stop workload</Button>)
