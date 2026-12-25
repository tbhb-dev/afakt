// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import type { APIContext, InferGetStaticPropsType } from "astro"
import { copies, copy } from "../../../../../records/rules-markdown"

export const getStaticPaths = () => copies("design")
export const GET = ({ props }: APIContext<InferGetStaticPropsType<typeof getStaticPaths>>) => copy("design", props.entry)
