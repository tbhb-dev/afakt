// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The first rules of RFC 0018 (tbhb-dev/afakt#3008), for the tree that grows beside
// the present one. M1 to M52 are its numbers. They take no exceptions.

package layers_test

import (
	"go/ast"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	// The rows of the table "Imports" that more than one place names.
	rootRow, eventsRow, declRow, jobRow       = "root", "events", "declarations", "job"
	cliRow, programRow, fakesRow, subscribers = "cli", "program", "fakes", "subscribers"
	osRow                                     = "osdrivers"

	modules = "internal/modules/"
	sdkRule = "M21"
	trees   = "RFC 0018's two trees"
)

var (
	// newTree is what RFC 0018 adds. The rest of internal and cmd is the present tree.
	newTree = regexp.MustCompile(`^(internal/(modules|platform|httpapi|guestclient)|sdk|` +
		`cmd/([^/]+-next|afakt-release|afakt-dev))(/|$)`)
	presentTree = regexp.MustCompile(`^(internal|cmd)(/|$)`)

	// programs are the packages for the programs in the table of wiring.md.
	programs = regexp.MustCompile(`^(af|afakt(server|worker|workload|workloadproxy|watchdog|` +
		`guest|guestinit|launch|up|release|dev)?)$`)
	declared = regexp.MustCompile(`^(actions|alarms|faults|settings)$`)
	inner    = regexp.MustCompile(
		`^(domain|app|store|mcp|cli|workflows|activities|subscribers|adapters|guest|wiring)$`,
	)
	// guestClients can import internal/guestclient: its own folders, and M51's two.
	guestClients = regexp.MustCompile(`^internal/(guestclient/|` +
		`(httpapi/guest|modules/workloads/afaktworkloadproxy)/[^/]+$)`)
)

// imports is the table "Imports" of modules.md: what a folder of a module imports from
// it.
func imports() map[string]string {
	const (
		edge       = "app domain root events job"
		everything = "root events declarations domain app store mcp cli workflows " +
			"activities subscribers adapters osdrivers guest job wiring fakes"
	)

	return map[string]string{
		rootRow: "", eventsRow: rootRow, declRow: rootRow, jobRow: rootRow, "domain": rootRow,
		osRow: "root osdrivers", "app": "domain root events job",
		"store": edge, "mcp": edge, "activities": edge, subscribers: edge,
		"adapters": edge + " osdrivers", "workflows": "activities domain root events",
		"guest": "root job osdrivers", cliRow: "domain root job",
		programRow: everything, "wiring": everything,
	}
}

// place is where a package is in a module, and its row of the table.
type place struct{ module, rel, row string }

func placeOf(folder string) place {
	rest, ok := strings.CutPrefix(folder, modules)
	if !ok {
		return place{module: "", rel: "", row: ""}
	}

	name, rel, _ := strings.Cut(rest, "/")

	return place{module: name, rel: rel, row: rowOf(name, rel)}
}

// rowOf names the row of a folder, or nothing for a public folder that M2 refuses.
func rowOf(name, rel string) string {
	switch {
	case rel == "":
		return rootRow
	case rel == eventsRow:
		return rel
	case rel == name+"test":
		return fakesRow
	case declared.MatchString(rel):
		return declRow
	case programs.MatchString(rel):
		return programRow
	case !strings.HasPrefix(rel+"/", "internal/"):
		return ""
	case slices.Contains(strings.Split(rel, "/"), osRow):
		return osRow
	case inner.MatchString(home(rel)):
		return home(rel)
	default:
		return jobRow
	}
}

// home is the folder of a module's internal/ that a folder is in, or nothing.
func home(rel string) string {
	if parts := strings.Split(rel+"/", "/"); parts[0] == "internal" {
		return parts[1]
	}

	return ""
}

// mayImport says whether a folder of a module may import another folder of it.
func mayImport(from, target place) bool {
	switch {
	case target.row == declRow && (from.row == programRow || home(from.rel) != ""):
		return true
	case from.row == cliRow && target.row == cliRow:
		return strings.HasPrefix(target.rel, from.rel+"/")
	case from.row != osRow && home(from.rel) != "" && home(from.rel) == home(target.rel):
		return true
	default:
		return slices.Contains(strings.Fields(imports()[from.row]), target.row)
	}
}

// treeOf says which of the two trees a folder is in, if it's in one.
func treeOf(folder string) string {
	switch {
	case newTree.MatchString(folder):
		return "new"
	case presentTree.MatchString(folder):
		return "present"
	}

	return ""
}

// refusal returns the rule that an import of a file breaks, and what to do instead, or
// nothing.
func refusal(name, local string) (string, string) {
	from, target := placeOf(path.Dir(name)), placeOf(local)
	mine, its := treeOf(path.Dir(name)), treeOf(local)

	switch {
	case mine != "" && its != "" && mine != its:
		return trees, "The new tree and the present one don't import each other. Each has " +
			"its own copy of the code until the switch"
	case from.module == "workloads" && target.module == "agents":
		return "M19", "Workloads don't know agents. Let agents call workloads instead"
	case strings.HasPrefix(local+"/", "internal/guestclient/") && !guestClients.MatchString(name):
		return "M51", "Only the workload proxy and httpapi/guest call a guest. Let one of them do it"
	case target.module != "" && from.module == "":
		return fromOutside(name, target.row)
	default:
		return inside(name, local)
	}
}

// fromOutside is refusal for a file outside the modules that imports one.
func fromOutside(name, row string) (string, string) {
	switch {
	case strings.HasPrefix(name, "internal/platform/"):
		return "M20", "Move what's shared into internal/platform, or this code into the module"
	case strings.HasPrefix(name, "sdk/"):
		return sdkRule, "Other programs import sdk. Use its own types, and convert in cli"
	case strings.HasPrefix(name, "internal/httpapi/") && !strings.HasSuffix(name, "_test.go") &&
		row != rootRow && row != declRow:
		return "M50", "A handler imports a module's root and declarations. Declare what it " +
			"calls in handler.go, and let cmd pass it in"
	default:
		return "", ""
	}
}

// ruled says whether the rules inside a module hold a file. Tests and fakes are free.
func ruled(name string) bool {
	from := placeOf(path.Dir(name))

	return from.module != "" && from.row != fakesRow && !strings.HasSuffix(name, "_test.go")
}

// inside is refusal for a file of a module.
func inside(name, local string) (string, string) {
	from, target := placeOf(path.Dir(name)), placeOf(local)

	switch {
	case !ruled(name):
		return "", ""
	case !slices.Contains(strings.Fields(imports()[from.row]), osRow) &&
		slices.Contains(strings.Split(local, "/"), osRow):
		return "M17", "Declare an interface in app, and call code for one system from adapters"
	case strings.HasPrefix(local, "sdk/") &&
		!slices.Contains([]string{cliRow, "adapters", programRow}, from.row):
		return sdkRule, "Only cli, adapters, and program packages import sdk. Let one of them do it"
	case from.row == "workflows" && target.rel == "settings":
		return "M16", "A replay could read a changed value. Read it in an activity, and pass it in"
	case from.row == "workflows" && target.row == "app":
		return "M52", "A workflow doesn't import app. Call it from an activity"
	default:
		return byRow(from, target)
	}
}

// byRow holds an import of a module against the table "Imports".
func byRow(from, target place) (string, string) {
	row, listed := imports()[from.row]
	public := slices.Contains([]string{rootRow, declRow, eventsRow}, target.row)
	own := target.module == from.module

	switch {
	case !listed || target.module == "" || own && mayImport(from, target) || !own && public:
		return "", ""
	case !own:
		return "M15", "Of another module, import only its root, events, and declarations. " +
			"Declare an interface in app, and let cmd pass the value in"
	}

	rule := "M15"
	if from.row == jobRow {
		rule = "M3"
	}

	return rule, "The row " + from.row + " of the table Imports in modules.md names [" + row +
		"], and folders in internal/ import declarations too. Declare an interface for the rest"
}

// call is an import of one module by another, which M18 counts.
type call struct {
	file     source
	at       *ast.ImportSpec
	to, what string
}

// reaches says whether the calls of one module lead to another.
func reaches(calls map[string][]call, from, end string, seen map[string]bool) bool {
	seen[from] = true

	return slices.ContainsFunc(calls[from], func(next call) bool {
		return next.to == end || !seen[next.to] && reaches(calls, next.to, end, seen)
	})
}

// checkFolder looks at where a file is, for M1 and M2.
func checkFolder(file source, names []string) {
	own := placeOf(path.Dir(file.name))

	if path.Dir(file.name)+"/" == modules {
		file.refuse(file.code, "is in no module", "M1", "Move it into "+modules+"<module>/")
	}

	if own.module != "" && own.row == "" {
		file.refuse(file.code, "is in a public folder that no list names", "M2",
			"Use events, actions, alarms, faults, settings, "+own.module+"test, or a program's "+
				"name, or move it below "+modules+own.module+"/internal/")
	}

	if doc := modules + own.module + "/doc.go"; own.module != "" && !slices.Contains(names, doc) {
		file.name = doc
		file.refuse(file.code, "is missing", "M1", "Add it, and say there what the module is for")
	}
}

// checkModuleImports refuses what a file may not import, and notes what M18 counts.
func checkModuleImports(file source, calls map[string][]call) {
	from := placeOf(path.Dir(file.name))
	counted := ruled(file.name) && home(from.rel) != subscribers

	for _, imported := range file.code.Imports {
		what, err := strconv.Unquote(imported.Path.Value)
		local, ours := strings.CutPrefix(what, module)

		if err != nil || !ours {
			continue
		}

		if rule, advice := refusal(file.name, local); rule != "" {
			file.refuse(imported, "imports "+local, rule, advice)
		}

		if to := placeOf(local).module; counted && to != "" && to != from.module {
			calls[from.module] = append(calls[from.module], call{file, imported, to, local})
		}
	}
}

func checkModules(repository fs.FS) (map[string]breach, error) {
	names, err := goFiles(repository)
	if err != nil {
		return nil, err
	}

	found, calls := map[string]breach{}, map[string][]call{}

	for _, name := range names {
		file, err := parse(repository, name)
		if err != nil {
			return nil, err
		}

		file.found = found
		checkFolder(file, names)
		checkModuleImports(file, calls)
	}

	for from, made := range calls {
		for _, one := range made {
			if reaches(calls, one.to, from, map[string]bool{}) {
				one.file.refuse(one.at, "imports "+one.what, "M18", from+" and "+one.to+" call "+
					"each other, perhaps through others. Let the lower one publish an event instead")
			}
		}
	}

	return found, nil
}

func TestModules(t *testing.T) {
	t.Parallel()

	found, err := checkModules(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range slices.Sorted(maps.Keys(found)) {
		file, what, _ := strings.Cut(name, " ")
		t.Errorf("%s:%d %s, against %s. %s. See RFC 0018 (tbhb-dev/afakt#3008), rules.md",
			file, found[name].line, what, found[name].rule, found[name].advice)
	}
}

// broken returns the rules that planted files break. Each file has one import of this
// repository, or none. Each module but nodoc gets its doc.go.
func broken(t *testing.T, files map[string]string) string {
	t.Helper()

	planted := fstest.MapFS{}

	for name, imported := range files {
		text := "package q\n"
		if imported != "" {
			text += `import _ "` + module + imported + "\"\n"
		}

		planted[name] = goFile(text)

		if own := placeOf(path.Dir(name)).module; own != "" && own != "nodoc" {
			planted[modules+own+"/doc.go"] = goFile("package q\n")
		}
	}

	found, err := checkModules(planted)
	if err != nil {
		t.Fatal(err)
	}

	rules := make([]string, 0, len(found))
	for _, one := range found {
		rules = append(rules, one.rule)
	}

	slices.Sort(rules)

	return strings.Join(slices.Compact(rules), ", ")
}

// oneImport checks what a file with one import, or none, breaks.
func oneImport(t *testing.T, file, imported, want string) {
	t.Helper()

	if got := broken(t, map[string]string{file: imported}); got != want {
		t.Errorf("%s importing %q: got %q, want %q", file, imported, got, want)
	}
}

// The folders and files that the tables use.
const (
	mine       = modules + "m/"
	mineRoot   = modules + "m"
	other      = modules + "n"
	appDir     = mine + "internal/app"
	domainDir  = mine + "internal/domain"
	storeDir   = mine + "internal/store"
	cliDir     = mine + "internal/cli/af/pr"
	flowsDir   = mine + "internal/workflows"
	actsDir    = mine + "internal/activities"
	serverDir  = mine + "afaktserver"
	jobDir     = mine + "internal/prsize"
	guestDir   = mine + "internal/guest/runtime"
	system     = "internal/platform/osdrivers/files"
	client     = "internal/guestclient"
	adapter    = mine + "internal/adapters/a/x.go"
	agentsRoot = modules + "agents"
)

// Each row of the table Imports, and each other rule, with an import that passes it and
// one that breaks it.
func TestModuleRules(t *testing.T) {
	t.Parallel()

	const (
		api  = "internal/httpapi/g/x.go"
		next = "cmd/p-next/main.go"
		work = modules + "workloads/internal/app/x.go"
		row  = "M15"
	)

	for _, test := range []struct{ rule, file, may, mayNot string }{
		{row, mine + "x.go", "internal/platform/health", mine + "events"},
		{row, mine + "events/x.go", mineRoot, domainDir},
		{row, mine + "faults/x.go", mineRoot, mine + "alarms"},
		{row, mine + "internal/osdrivers/f/x.go", mineRoot, jobDir},
		{row, mine + "internal/adapters/a/osdrivers/x.go", mine + "internal/osdrivers/f", adapter},
		{row, domainDir + "/x.go", mine + "settings", jobDir},
		{row, appDir + "/x.go", jobDir, storeDir},
		{row, storeDir + "/x.go", jobDir, mine + "internal/adapters/a"},
		{row, storeDir + "/x.go", storeDir + "/migrate", serverDir},
		{row, adapter, jobDir, storeDir},
		{row, mine + "internal/mcp/x.go", jobDir, actsDir},
		{row, actsDir + "/x.go", jobDir, flowsDir},
		{row, flowsDir + "/x.go", actsDir, jobDir},
		{row, mine + "internal/subscribers/n.go", jobDir, actsDir},
		{row, guestDir + "/x.go", jobDir, appDir},
		{row, cliDir + "/pr.go", cliDir + "/check", appDir},
		{row, cliDir + "/check/check.go", jobDir, cliDir},
		{row, serverDir + "/x.go", guestDir, mine + "afaktworker"},
		{row, mine + "internal/wiring/x.go", guestDir, serverDir},
		{row, appDir + "/x.go", other, other + "/afaktserver"},
		{"M3", jobDir + "/x.go", jobDir + "/sub", domainDir},
		{"M16", flowsDir + "/x.go", domainDir, mine + "settings"},
		{"M52", flowsDir + "/x.go", actsDir, appDir},
		{"M17", adapter, system, ""},
		{"M17", guestDir + "/x.go", system, ""},
		{"M17", serverDir + "/x.go", system, ""},
		{"M17", mine + "internal/wiring/x.go", system, ""},
		{"M19", work, other, agentsRoot},
		{"M20", "internal/platform/q/x.go", "internal/platform/config", mineRoot},
		{sdkRule, "sdk/go/x.go", "sdk/go/common", mineRoot},
		{sdkRule, appDir + "/x.go", domainDir, "sdk/go"},
		{"M50", api, mine + "faults", mine + "events"},
		{trees, mine + "x.go", "", "internal/domain/p"},
		{trees, "internal/guestclient/x.go", "", "internal/guest"},
		{trees, next, serverDir, "internal/config"},
		{trees, "cmd/p/main.go", "internal/config", "sdk/go"},
		{trees, "internal/app/p/p.go", "", mineRoot},
	} {
		oneImport(t, test.file, test.may, "")

		if test.mayNot != "" {
			oneImport(t, test.file, test.mayNot, test.rule)
		}
	}

	for _, file := range strings.Fields("domain app store mcp activities workflows subscribers cli prsize") {
		oneImport(t, mine+"internal/"+file+"/x.go", system, "M17")
	}
}

// Where a file may be, and what the rules leave alone.
func TestModuleFolders(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ file, imported, want string }{
		{modules + "nodoc/x.go", "", "M1"},
		{modules + "x.go", "", "M1"},
		{mine + "mtest/x.go", "", ""},
		{mine + "afaktworkloadproxy/x.go", "", ""},
		{mine + "stores/x.go", "", "M2"},
		{mine + "afaktservernext/x.go", "", "M2"},
		{mine + "events/v1/x.go", "", "M2"},
		{appDir + "/x_test.go", mine + "mtest", ""},
		{modules + "workloads/internal/subscribers/agents.go", agentsRoot + "/events", "M19"},
		{modules + "workloads/afaktworkloadproxy/x.go", client, ""},
		{"internal/httpapi/guest/x.go", client, ""},
		{client + "/x_test.go", client, ""},
		{"internal/httpapi/g/x_test.go", client, "M51"},
		{modules + "models/afaktworkloadproxy/x.go", client, "M51"},
		{cliDir + "/pr.go", "sdk/go/worker", ""},
		{"internal/httpapi/g/x.go", mineRoot, ""},
		{"cmd/afakt-dev/main.go", modules + "afaktdev/afaktdev", ""},
		{"test/integration/x_test.go", serverDir, ""},
	} {
		oneImport(t, test.file, test.imported, test.want)
	}
}

func TestModuleCycles(t *testing.T) {
	t.Parallel()

	const (
		first  = modules + "a/internal/app/x.go"
		second = modules + "b/internal/app/x.go"
		third  = modules + "c/internal/app/x.go"
		heard  = modules + "b/internal/subscribers/a.go"
	)

	for _, test := range []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{first: modules + "b", second: modules + "c"}, ""},
		{map[string]string{first: modules + "b", second: modules + "c", third: modules + "a"}, "M18"},
		{map[string]string{first: modules + "b", heard: modules + "a/events"}, ""},
	} {
		if got := broken(t, test.files); got != test.want {
			t.Errorf("%v: got %q, want %q", test.files, got, test.want)
		}
	}
}
