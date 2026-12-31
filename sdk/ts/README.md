<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# TypeScript SDK

Build the JavaScript and TypeScript declarations with `bazelisk build //sdk/ts:pkg`. The package is `@afakt/sdk`. Bazel generates its API types from the joined OpenAPI files.

```ts
import { createClient } from '@afakt/sdk'

const server = createClient({ baseUrl: 'http://127.0.0.1:8421' })
const { data: health } = await server.GET('/api/v1/system/health')
const { data: version } = await server.GET('/api/v1/system/version')
console.log(health?.status, version?.version)
```

Pass headers and cancellation in the options of each call. A `ResponseError` gives the HTTP status, headers, and parsed problem document if one arrived. Treat the document as untrusted input. A `RequestError` with kind `unknown-result` means a write may have reached the server. Read the affected state before trying the write again.
