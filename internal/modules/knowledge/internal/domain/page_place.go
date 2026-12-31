// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"path"
	"strings"
)

const (
	markdownFolder = Folder + "/content/docs/"
	siteFolder     = Folder + "/pages/"
)

// IsCandidate reports whether a normalized repository-relative path belongs to
// a record or a Markdown page. The site leaves out Markdown files that start
// with an underscore.
func IsCandidate(name string) bool {
	if IsRecord(name) {
		return true
	}

	extension := path.Ext(name)

	return strings.HasPrefix(name, markdownFolder) && !strings.HasPrefix(path.Base(name), "_") &&
		(extension == ".md" || extension == ".mdx")
}

// SitePage returns the path of an Astro page as Corpus.SitePages has it, and
// whether the repository-relative path belongs to one.
func SitePage(name string) (string, bool) {
	relative, ok := strings.CutPrefix(name, siteFolder)

	return relative, ok && path.Ext(relative) == ".astro"
}
