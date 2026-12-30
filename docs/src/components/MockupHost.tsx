// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { lazy, Suspense, useMemo, type ComponentType } from "react"

const files = import.meta.glob<{ default: ComponentType }>("../content/docs/knowledge/rfcs/**/*.mockup.tsx")

export default function MockupHost({ name }: { name: string }) {
  const Screen = useMemo(() => lazy(files[`../content/docs/knowledge/rfcs/${name}.mockup.tsx`]!), [name])
  return <Suspense fallback={null}><Screen /></Suspense>
}
