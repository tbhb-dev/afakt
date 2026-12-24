// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { page } from "../records/markdown"
import { description, markdown, title } from "../start"

export const GET = async () => page(title, description, await markdown())
