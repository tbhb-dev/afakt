// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Planted: a cycle through a helper, which two rules refuse.
import { b } from "./helper.ts";

export const a = (): number => b() + 1;
