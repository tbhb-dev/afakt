// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { description, markdown, title } from "../start"

export const GET = async () => new Response(`# ${title}\n\n> ${description}\n\n${await markdown()}\n`)
