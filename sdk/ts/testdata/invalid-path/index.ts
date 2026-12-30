// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { createClient } from '../../src/index.js'

await createClient({ baseUrl: 'http://localhost' }).GET('/api/v1/no-such-group', {})
