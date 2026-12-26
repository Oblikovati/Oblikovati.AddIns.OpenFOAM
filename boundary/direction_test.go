// SPDX-License-Identifier: GPL-3.0-or-later

package boundary_test

import (
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"oblikovati.org/flow/boundary"
)

const flowModule = "oblikovati.org/flow"

// permittedImports has each package after all packages that it imports, so no arrow points back.
// AGENTS.md has the same list. The key "." is the root, and the names are below flow/.
var permittedImports = []struct{ folder, imports string }{
	{"flow/foamdict", ""},
	{"flow/foamlog", ""},
	{"flow/guard", ""},
	{"flow/study", ""},
	{"flow/vtp", ""},
	{"flow/domain", "study"},
	{"flow/fluids", "study"},
	{"flow/foamrun", "guard"},
	{"flow/casegen", "domain foamdict study"},
	{"flow/pipeline", "casegen domain foamlog foamrun guard study vtp"},
	{"flow/studybook", "foamlog foamrun pipeline study"},
	{"flow/hostlink", "domain study"},
	{"flow/panels", "domain fluids foamlog pipeline study studybook"},
	{"flow/picture", "domain panels pipeline studybook vtp"},
	{"flow/session", "casegen domain foamlog foamrun guard hostlink panels picture pipeline study studybook vtp"},
	{".", "foamrun guard pipeline session"},
	{"cmd/flowcase", "casegen domain foamrun pipeline study vtp"},
	{"flow/flowtest", "casegen domain foamrun study"},
	{"flow/hosttest", "domain"},
}

func TestPackagesImportOnlyWhatIsPermitted(t *testing.T) {
	found := productImports(t)
	for i, p := range permittedImports {
		if got := strings.Join(found[p.folder], " "); got != p.imports {
			t.Errorf("%s: got the imports %q, want %q", p.folder, got, p.imports)
		}
		for _, name := range strings.Fields(p.imports) {
			above := slices.ContainsFunc(permittedImports[:i], func(other struct{ folder, imports string }) bool { return other.folder == "flow/"+name })
			if !above {
				t.Errorf("%s: %s is not above it in the list, so the arrow points back", p.folder, name)
			}
		}
		delete(found, p.folder)
	}
	if len(found) != 0 {
		t.Errorf("got the packages %q, want each one in the list", found)
	}
}

// The people and the agents read the list in AGENTS.md, so it must be the same.
func TestDirectionIsInTheInstructions(t *testing.T) {
	raw, err := os.ReadFile("../AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range permittedImports {
		if row := rowOfPackage(string(raw), p.folder); row != p.imports {
			t.Errorf("%s: AGENTS.md has the imports %q, want %q", p.folder, row, p.imports)
		}
	}
}

// productImports gives the imports of this module by folder, sorted and without the tests.
func productImports(t *testing.T) map[string][]string {
	t.Helper()
	all, err := boundary.ForeignImports("..", nil)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string][]string{}
	for _, entry := range all {
		file, imported, _ := strings.Cut(entry, ": ")
		name, isOwn := strings.CutPrefix(imported, flowModule+"/flow/")
		if folder := path.Dir(file); isOwn && !strings.HasSuffix(file, "_test.go") && !isTestOnly(folder) && !slices.Contains(found[folder], name) {
			found[folder] = append(found[folder], name)
		}
	}
	for _, names := range found {
		slices.Sort(names)
	}
	return found
}

// isTestOnly is for the folders whose only purpose is a test with a build tag.
func isTestOnly(folder string) bool { return folder == "livetest" || folder == "solvertest" }

// rowOfPackage reads the imports of one package from the table of the instructions.
func rowOfPackage(instructions, folder string) string {
	name := map[string]string{".": "the root", "cmd/flowcase": "`cmd/flowcase`"}[folder]
	if name == "" {
		name = "`" + path.Base(folder) + "`"
	}
	_, table, _ := strings.Cut(instructions, "| Package | Its imports from this module |")
	for line := range strings.Lines(table) {
		cells := strings.Split(line, "|")
		if len(cells) == 4 && slices.Contains(strings.Split(strings.TrimSpace(cells[1]), ", "), name) {
			imports := strings.NewReplacer("`", "", ",", "", "none", "").Replace(cells[2])
			return strings.TrimSpace(imports)
		}
	}
	return "no row"
}
