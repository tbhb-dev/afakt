// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

type Check = { method: string; level?: "part" | "whole"; platforms?: string[] }

const design: Record<string, string> = {
  "model-checking": "Model checking of the design",
  "review-of-design": "Review of the design",
  proof: "Proof about the design",
}

/** Says what somebody checks, and where, such as "Test of this part alone, on Linux". */
export const how = ({ method, level, platforms }: Check) => design[method]
  ?? `${method[0]!.toUpperCase()}${method.slice(1)} of ${level === "whole" ? "afakt as a whole" : "this part alone"}${platforms ? `, on ${new Intl.ListFormat("en").format(platforms)}` : ""}`
