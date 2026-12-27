// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { draftsMarkdown, siteDrafts } from "../../../../../records/rule-drafts"

export const GET = () => draftsMarkdown(siteDrafts())
