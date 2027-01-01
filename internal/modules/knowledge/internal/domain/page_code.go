// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

// Hold keeps the contents of the named files for the rules.
func (c *Corpus) Hold(files Files) { c.named = files.Data }

// Content returns what a named file has, and whether the corpus holds it.
func (c *Corpus) Content(name string) ([]byte, bool) {
	content, held := c.named[name]

	return content, held
}

// Retired reports whether the status says that the page is no longer in use.
func (p *Page) Retired() bool {
	status := p.Status()

	return status == "retired" || status == "deprecated"
}
