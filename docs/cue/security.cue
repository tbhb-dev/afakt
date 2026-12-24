// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The security pages: one page for each control and each item of the threat model.
package docs

import (
	"list"
	"strconv"
	"strings"
)

// The fields that all of these types have. Each type adds its own and closes the set.
#SecurityItem: {
	type!:         string
	title!:        #OneLine
	description!:  #OneLine
	status!:       "draft" | "stable" | "deprecated"
	tags!:         [#Slug, ...#Slug] & list.UniqueItems()
	updated!:      #Date
	sidebar!:      #PageSidebar & {order!: int}
	"x-afakt-id"!: #Id
	// The label changes when an earlier item is removed, so only these pages should use it.
	"x-afakt-label"!: =~"^[A-Z]+[1-9][0-9]*$"
	// Each size, time or count that the page shows, and the code that sets it.
	"x-afakt-values"?: [_, ...] & [...{
		text!: #OneLine
		file!: =~"^[a-z][A-Za-z0-9_./-]*\\.(go|sh)$"
		code!: #OneLine
	}]
}

#PageFile:     "[a-z0-9]+(-[a-z0-9]+)*\\.md$"
#ThreatTarget: =~"^\\.\\./threats/\(#PageFile)"

#Control: {
	#SecurityItem...
	status~(S)!:       _
	type!:             "Security Control"
	"x-afakt-tested"!: "none" | "partial" | "automated" | "real-guest"
	"x-afakt-relations"!: #Relations & {#type: "Security Control", #retired: S == "deprecated"} & {
		satisfies?: [...(#URL | =~"^\\.\\./guarantees/\(#PageFile)")]
		mitigates!: [...(#URL | #ThreatTarget)] & list.MatchN(>=1, #ThreatTarget)
	}
	// The code that carries out the control. Paths start at the repository root.
	"x-afakt-code"!: [_, ...] & [...{
		file!:  =~"^[a-z][A-Za-z0-9_./-]*\\.(go|sh)$"
		names?: [_, ...] & list.UniqueItems() & [...=~"^[A-Za-z_][A-Za-z0-9_]*$"]
	}]
	// What the control has to do, one testable statement each. A requirement without evidence is a gap.
	"x-afakt-requirements"!: [_, ...] & [...{
		id!:   #Slug
		text!: #OneLine
		evidence!: [...{
			test!:  =~"^[a-z][A-Za-z0-9_./-]*_test\\.go#Test[A-Za-z0-9_]+$"
			shows!: "stand-in" | "real-guest"
		}]
	}]
}

// MAESTRO's risk matrix: severity, then likelihood.
#Risk: {
	critical: {unlikely: "high", possible: "critical", likely: "critical", "very-likely": "critical"}
	high:     {unlikely: "medium", possible: "high", likely: "critical", "very-likely": "critical"}
	medium:   {unlikely: "low", possible: "medium", likely: "high", "very-likely": "high"}
	low:      {unlikely: "low", possible: "low", likely: "medium", "very-likely": "medium"}
}

#Threat: {
	#SecurityItem...
	status~(S)!:                  _
	type!:                        "Threat"
	"x-afakt-threat-severity"!:   "low" | "medium" | "high" | "critical"
	"x-afakt-threat-likelihood"!: "unlikely" | "possible" | "likely" | "very-likely"
	"x-afakt-threat-risk"!:       "low" | "medium" | "high" | "critical"
	"x-afakt-layers"!:            [_, ...] & list.UniqueItems() & [...=~"^L[1-7]$"]
	"x-afakt-asi"!:               [_, ...] & list.UniqueItems() & [...=~"^T[1-9][0-9]*$"]
	"x-afakt-relations"!:         #Relations & {#type: "Threat", #retired: S == "deprecated"} & {"carried-out-by"!: [_, ...] & list.UniqueItems() & [...=~"^\\.\\./actors/\(#PageFile)"]}
}

#Guarantee: {
	#SecurityItem...
	status~(S)!:          _
	type!:                "Host Guarantee"
	"x-afakt-relations"?: #Relations & {#type: "Host Guarantee", #retired: S == "deprecated"}
}

#Zone: {
	#SecurityItem...
	status~(S)!:          _
	type!:                "Trust Zone"
	"x-afakt-relations"?: #Relations & {#type: "Trust Zone", #retired: S == "deprecated"}
}

#TrustBoundary: {
	#SecurityItem...
	status~(S)!: _
	type!:       "Trust Boundary"
	"x-afakt-relations"!: #Relations & {#type: "Trust Boundary", #retired: S == "deprecated"} & {
		"goes-from"!:    [_] & [...=~"^\\.\\./zones/\(#PageFile)"]
		"goes-to"!:      [_] & [...=~"^\\.\\./zones/\(#PageFile)"]
		"protected-by"!: [_, ...] & list.UniqueItems() & [...=~"^\\.\\./controls/\(#PageFile)"]
	}
}

#ThreatActor: {
	#SecurityItem...
	status~(S)!:                      _
	type!:                            "Threat Actor"
	"x-afakt-threat-actor-priority"!: "low" | "medium" | "high"
	"x-afakt-relations"?:             #Relations & {#type: "Threat Actor", #retired: S == "deprecated"}
}

#Assumption: {
	#SecurityItem...
	status~(S)!:          _
	type!:                "Security Assumption"
	"x-afakt-relations"?: #Relations & {#type: "Security Assumption", #retired: S == "deprecated"} & {
		"relied-on-by"?: [_, ...] & list.UniqueItems() & [...=~"^\\.\\./boundaries/\(#PageFile)"]
	}
}

#Asset: {
	#SecurityItem...
	status~(S)!:            _
	type!:                  "Asset"
	"x-afakt-asset-class"!: "internal" | "confidential" | "restricted"
	"x-afakt-relations"!: #Relations & {#type: "Asset", #retired: S == "deprecated"} & {
		crosses?:        [_, ...] & list.UniqueItems() & [...=~"^\\.\\./boundaries/\(#PageFile)"]
		"protected-by"!: [_, ...] & list.UniqueItems() & [...=~"^\\.\\./controls/\(#PageFile)"]
	}
}

// The label ends the title and sets the order. The body repeats the title, then has the type's sections.
// Not a definition, because a definition would refuse the fields that each type adds.
_securityPage: {
	#prefix:   string
	#sections: [...string]
	frontmatter: {
		"x-afakt-label"!: =~"^\(#prefix)[0-9]+$"
		title!:           strings.HasSuffix(" (" + frontmatter."x-afakt-label" + ")")
		sidebar!: order!: strconv.Atoi(strings.TrimPrefix(frontmatter."x-afakt-label", #prefix))
		...
	}
	outline: {
		preamble: []
		headings: [{level: 1, title: frontmatter.title, blocks: [_, ...]}, ...{level: >=2}]
		sections: [for h in outline.headings if h.level == 2 {h.title}]
		sections: #sections
		...
	}
}

if frontmatter.type == "Security Control" {
	_securityPage & {#prefix: "C", #sections: ["How it works", "Requirements", "Limits", "Source files"]}
	frontmatter: #Control
}
if frontmatter.type == "Threat" {
	_securityPage & {#prefix: "R", #sections: ["Attack", "Controls", "Residual"]}
	frontmatter: #Threat
	frontmatter: "x-afakt-threat-risk"!: #Risk[frontmatter."x-afakt-threat-severity"][frontmatter."x-afakt-threat-likelihood"]
}
if frontmatter.type == "Host Guarantee" {
	_securityPage & {#prefix: "G", #sections: ["Upheld by"]}
	frontmatter: #Guarantee
}
if frontmatter.type == "Trust Zone" {
	_securityPage & {#prefix: "Z", #sections: ["Boundaries"]}
	frontmatter: #Zone
}
if frontmatter.type == "Trust Boundary" {
	_securityPage & {#prefix: "TB", #sections: ["What crosses", "What protects it"]}
	frontmatter: #TrustBoundary
}
if frontmatter.type == "Threat Actor" {
	_securityPage & {#prefix: "TA", #sections: ["Starts with", "Wants", "Threats"]}
	frontmatter: #ThreatActor
}
if frontmatter.type == "Security Assumption" {
	_securityPage & {#prefix: "A", #sections: ["If it's wrong"]}
	frontmatter: #Assumption
}
if frontmatter.type == "Asset" {
	_securityPage & {#prefix: "AF", #sections: ["Location", "When it's destroyed", "Controls"]}
	frontmatter: #Asset
}
