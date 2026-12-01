// Package depgraph reads the modules Terraform has vendored into
// .terraform/modules and reports the provider constraints they declare.
//
// Provider constraints intersect across the whole module tree, so a ceiling
// declared inside a shared module binds every configuration that depends on
// it. Those declarations live outside the repository being scanned, which is
// why they have to be read from the vendored copies.
package depgraph

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/provlift/provlift/internal/discovery"
	"github.com/provlift/provlift/internal/model"
)

// manifestPath returns where Terraform records the modules it has installed
// for rootDir. TF_DATA_DIR moves the whole data directory, and Terraform reads
// a relative value against its working directory, which is the root module.
func manifestPath(rootDir string) string {
	dataDir := os.Getenv("TF_DATA_DIR")
	if dataDir == "" {
		dataDir = ".terraform"
	}
	if !filepath.IsAbs(dataDir) {
		dataDir = filepath.Join(rootDir, dataDir)
	}
	return filepath.Join(dataDir, "modules", "modules.json")
}

// Requirement is one provider constraint declared by one vendored module.
type Requirement struct {
	// Module is the module call key, e.g. "azure_region".
	Module string `json:"module"`

	// Source is the raw source address, e.g. a git URL with a ref.
	Source string `json:"source"`

	// Ref is the version the source is pinned to, when the address carries
	// one. It is what has to change to lift the constraint.
	Ref string `json:"ref,omitempty"`

	Address    model.Address `json:"-"`
	Constraint string        `json:"constraint"`

	// Dir is the absolute directory of a module found by the repository scan
	// rather than vendored, so a module's own declaration is never reported as
	// a ceiling imposed on itself. It is empty for vendored modules.
	Dir string `json:"-"`
}

// Local reports the constraints declared by repository-local modules, keyed by
// their path relative to the scanned root.
func Local(modules []*model.Module) []Requirement {
	var out []Requirement
	for _, mod := range modules {
		for _, req := range mod.Requirements {
			if req.Constraint == "" {
				continue
			}
			out = append(out, Requirement{
				Module:     mod.RelDir,
				Address:    req.Address,
				Constraint: req.Constraint,
				Dir:        mod.Dir,
			})
		}
	}
	return out
}

// Label renders the module and its pinned version for reporting.
func (r Requirement) Label() string {
	name := r.Module
	if short := shortSource(r.Source); short != "" {
		name = short
	}
	if r.Ref != "" {
		return name + " " + r.Ref
	}
	return name
}

// Vendored reports whether Terraform has recorded a module manifest for
// rootDir.
//
// The distinction matters: where a manifest exists the vendored modules are a
// complete account of what the dependencies require, so a provider absent from
// Load's result genuinely has no external constraint. Without one, nothing is
// known and a weaker source has to be consulted.
func Vendored(rootDir string) bool {
	_, err := os.Stat(manifestPath(rootDir))
	return err == nil
}

// Load reports the provider constraints declared by modules vendored beneath
// rootDir. A module tree that has never been initialised yields no results and
// no error: there is simply nothing recorded yet.
func Load(rootDir string) ([]Requirement, error) {
	return LoadRegistry(rootDir, "")
}

// LoadRegistry is Load with the registry that sources without a hostname
// resolve against, so vendored requirements match the root module's.
func LoadRegistry(rootDir, registryHost string) ([]Requirement, error) {
	manifest, err := readManifest(rootDir)
	if err != nil || manifest == nil {
		return nil, err
	}

	modulesDir := filepath.Dir(manifestPath(rootDir))
	byKey := make(map[string]int, len(manifest.Modules))
	for i, entry := range manifest.Modules {
		byKey[entry.Key] = i
	}

	var out []Requirement
	for _, entry := range manifest.Modules {
		if entry.Key == "" {
			// The root module itself.
			continue
		}

		dir := entry.Dir
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(rootDir, filepath.FromSlash(dir))
		}

		module, source := entry.Key, entry.Source
		if isLocalSource(entry.Source) {
			// A local call made by the root, or by another repository-local
			// module, is already covered by the ordinary scan (see Local). A
			// local call made inside a vendored remote module lives under
			// .terraform/modules, which the scan skips, so read it here and
			// attribute it to the remote module that contains it.
			if !within(modulesDir, dir) {
				continue
			}
			parent, ok := remoteAncestor(manifest, byKey, entry.Key)
			if !ok {
				continue
			}
			module, source = parent.Key, parent.Source
		}

		for _, req := range discovery.RequirementsInRegistry(dir, registryHost) {
			if req.Constraint == "" {
				continue
			}
			out = append(out, Requirement{
				Module:     module,
				Source:     source,
				Ref:        refOf(source),
				Address:    req.Address,
				Constraint: req.Constraint,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Address.String() != out[j].Address.String() {
			return out[i].Address.String() < out[j].Address.String()
		}
		return out[i].Module < out[j].Module
	})
	return out, nil
}

// manifest is the part of modules.json this package reads.
type manifest struct {
	Modules []manifestEntry `json:"Modules"`
}

type manifestEntry struct {
	Key     string `json:"Key"`
	Source  string `json:"Source"`
	Version string `json:"Version"`
	Dir     string `json:"Dir"`
}

// remoteAncestor returns the nearest module call above key ("net" for
// "net.sub.inner") whose source is not local: the vendored module whose
// version has to change to lift a ceiling declared in one of its local
// submodules.
func remoteAncestor(m *manifest, byKey map[string]int, key string) (manifestEntry, bool) {
	for {
		i := strings.LastIndex(key, ".")
		if i < 0 {
			return manifestEntry{}, false
		}
		key = key[:i]
		idx, ok := byKey[key]
		if !ok {
			return manifestEntry{}, false
		}
		if entry := m.Modules[idx]; !isLocalSource(entry.Source) {
			return entry, true
		}
	}
}

// within reports whether path lies inside dir.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// readManifest returns nil, and no error, when rootDir has never been
// initialised.
func readManifest(rootDir string) (*manifest, error) {
	raw, err := os.ReadFile(manifestPath(rootDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Selection is one module call as Terraform last resolved it.
type Selection struct {
	Source string

	// Version is the resolved release of a registry module. Local and git
	// sources record none: their content is fixed by the path or ref in Source.
	Version string
}

// Selections reports the module calls Terraform has resolved for rootDir, keyed
// by call path (e.g. "network" or "network.subnets"). The boolean is false
// when nothing has been recorded yet, which is different from a root that
// calls no modules.
func Selections(rootDir string) (map[string]Selection, bool, error) {
	m, err := readManifest(rootDir)
	if err != nil || m == nil {
		return nil, false, err
	}
	out := map[string]Selection{}
	for _, entry := range m.Modules {
		if entry.Key != "" {
			out[entry.Key] = Selection{Source: entry.Source, Version: entry.Version}
		}
	}
	return out, true, nil
}

// For returns the requirements that apply to one provider.
func For(reqs []Requirement, addr model.Address) []Requirement {
	var out []Requirement
	for _, r := range reqs {
		if r.Address.Equals(addr) {
			out = append(out, r)
		}
	}
	return out
}

// Constraint combines the given requirements into a single constraint string,
// dropping duplicates.
func Constraint(reqs []Requirement) string {
	seen := map[string]bool{}
	var terms []string

	for _, r := range reqs {
		for _, term := range strings.Split(r.Constraint, ",") {
			term = strings.TrimSpace(term)
			if term != "" && !seen[term] {
				seen[term] = true
				terms = append(terms, term)
			}
		}
	}
	return strings.Join(terms, ", ")
}

// Sources lists the distinct modules behind the given requirements.
func Sources(reqs []Requirement) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range reqs {
		label := r.Label()
		if !seen[label] {
			seen[label] = true
			out = append(out, label)
		}
	}
	sort.Strings(out)
	return out
}

func isLocalSource(source string) bool {
	return source == "" || strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../")
}

// refOf extracts the pinned version from a source address, covering the
// `?ref=` form used by git sources and the trailing `//` form used elsewhere.
func refOf(source string) string {
	if i := strings.Index(source, "?ref="); i >= 0 {
		ref := source[i+len("?ref="):]
		if j := strings.IndexAny(ref, "&#"); j >= 0 {
			ref = ref[:j]
		}
		return ref
	}
	return ""
}

// shortSource reduces a source address to a repository name.
func shortSource(source string) string {
	s := source
	if i := strings.Index(s, "?"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(s, ".git")
	s = strings.TrimSuffix(s, "/")

	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return ""
}
