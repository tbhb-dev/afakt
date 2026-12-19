// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Linear sRGB channels of a six-digit hex color.
export declare function linearRgb(hex: string): [number, number, number]
// WCAG relative luminance of a six-digit hex color.
export declare function luminance(hex: string): number
