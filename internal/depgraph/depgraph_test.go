package depgraph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/provlift/provlift/internal/model"
)

// vendored builds a directory tree in the shape terraform init produces. Each
// entry is keyed by module name with a "source|constraint" value; an empty
// constraint means the module declares no required_providers.
func vendored(t *testing.T, modules map[string]string) string {
	t.Helper()

	root := t.TempDir()
	manifest := `{"Modules":[{"Key":"","Source":"","Dir":"."}`

	for key, spec := range modules {
		dir := filepath.Join(root, ".terraform", "modules", key)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}

		source, constraint, _ := strings.Cut(spec, "|")

		if constraint != "" {
			content := `terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "` + constraint + `"
    }
  }
}
`
			if err := os.WriteFile(filepath.Join(dir, "versions.tf"), []byte(content), 0o644); err != nil {
				t.Fatalf("writing versions.tf: %v", err)
			}
		}

		manifest += `,{"Key":"` + key + `","Source":"` + source +
			`","Dir":".terraform/modules/` + key + `"}`
	}
	manifest += `]}`

	manifestFile := filepath.Join(root, ".terraform", "modules", "modules.json")
	if err := os.WriteFile(manifestFile, []byte(manifest), 0o644); err != nil {
		t.Fatalf("writing manifest: %v", err)
	}
	return root
}

func azurerm(t *testing.T) model.Address {
	t.Helper()
	addr, err := model.ParseAddress("hashicorp/azurerm")
	if err != nil {
		t.Fatal(err)
	}
	return addr
}

func TestLoadReadsVendoredConstraints(t *testing.T) {
	// The shape found in a real repository: three shared modules each capping
	// the provider well below its newest release.
	root := vendored(t, map[string]string{
		"azure_region":            "git::https://github.com/acme/terraform-azurerm-regions.git?ref=v2.0.0|>= 4.11.0, <= 4.19.0",
		"resource_group":          "git::https://github.com/acme/terraform-azurerm-resource-group.git?ref=v3.0.0|>= 4.11.0, <= 4.19.0",
		"log_analytics_workspace": "git::https://github.com/acme/terraform-azurerm-log-analytics-workspace.git?ref=v1.4.5|>= 4.11.0, <= 4.19.0",
	})

	reqs, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reqs) != 3 {
		t.Fatalf("got %d requirements, want 3: %+v", len(reqs), reqs)
	}

	matched := For(reqs, azurerm(t))
	if len(matched) != 3 {
		t.Fatalf("For() returned %d, want 3", len(matched))
	}

	// Duplicate terms collapse into one constraint.
	if got := Constraint(matched); got != ">= 4.11.0, <= 4.19.0" {
		t.Errorf("Constraint() = %q, want \">= 4.11.0, <= 4.19.0\"", got)
	}

	sources := Sources(matched)
	if len(sources) != 3 {
		t.Fatalf("Sources() = %v, want 3 entries", sources)
	}
	// The repository name and its pinned ref are what identify the blocker.
	want := "terraform-azurerm-regions v2.0.0"
	var found bool
	for _, s := range sources {
		if s == want {
			found = true
		}
	}
	if !found {
		t.Errorf("Sources() = %v, missing %q", sources, want)
	}
}

func TestLoadIgnoresLocalModules(t *testing.T) {
	// A local module is already covered by the ordinary repository scan.
	root := vendored(t, map[string]string{
		"nested": "../..|>= 4.11.0, <= 4.19.0",
	})

	reqs, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reqs) != 0 {
		t.Errorf("Load() = %+v, want none for a local source", reqs)
	}
}

func TestLocalLabelsModulesByRepositoryPath(t *testing.T) {
	addr := azurerm(t)
	reqs := Local([]*model.Module{
		{Dir: "/repo/modules/network", RelDir: "modules/network", Requirements: []model.ProviderRequirement{
			{Address: addr, Constraint: "< 4.70.0"},
		}},
		{Dir: "/repo/modules/bare", RelDir: "modules/bare", Requirements: []model.ProviderRequirement{
			{Address: addr},
		}},
	})

	if len(reqs) != 1 {
		t.Fatalf("Local() = %+v, want only the module declaring a constraint", reqs)
	}
	if got := reqs[0].Label(); got != "modules/network" {
		t.Errorf("Label() = %q, want the repository path", got)
	}
	if reqs[0].Dir != "/repo/modules/network" {
		t.Errorf("Dir = %q, want the module's directory", reqs[0].Dir)
	}
}

func TestSelectionsReadsResolvedVersions(t *testing.T) {
	root := vendored(t, map[string]string{
		"vpc": "registry.terraform.io/acme/vpc/aws|",
	})
	got, recorded, err := Selections(root)
	if err != nil || !recorded {
		t.Fatalf("Selections() = %v, %t, %v; want a recorded manifest", got, recorded, err)
	}
	if _, isRoot := got[""]; isRoot || got["vpc"].Source != "registry.terraform.io/acme/vpc/aws" {
		t.Errorf("Selections() = %+v, want the vpc call and not the root itself", got)
	}

	if _, recorded, err := Selections(t.TempDir()); recorded || err != nil {
		t.Errorf("an uninitialised root reported recorded=%t, err=%v", recorded, err)
	}
}

func TestSelectionsHonoursTFDataDir(t *testing.T) {
	// TF_DATA_DIR moves the whole data directory. Terraform reads a relative
	// value against the root module, and an absolute one as is.
	manifest := `{"Modules":[{"Key":"","Source":"","Dir":"."},` +
		`{"Key":"vpc","Source":"registry.terraform.io/acme/vpc/aws","Version":"5.4.0","Dir":"x"}]}`
	write := func(dir string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "modules"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "modules", "modules.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	root := t.TempDir()
	write(filepath.Join(root, "tfdata"))
	absolute := t.TempDir()
	write(absolute)

	for _, dataDir := range []string{"tfdata", absolute} {
		t.Setenv("TF_DATA_DIR", dataDir)
		got, recorded, err := Selections(root)
		if err != nil || !recorded || got["vpc"].Version != "5.4.0" {
			t.Errorf("TF_DATA_DIR=%s: Selections() = %+v, %t, %v", dataDir, got, recorded, err)
		}
		if !Vendored(root) {
			t.Errorf("TF_DATA_DIR=%s: Vendored() = false", dataDir)
		}
	}
}

func TestLoadSkipsModulesDeclaringNoConstraint(t *testing.T) {
	root := vendored(t, map[string]string{
		"bare": "git::https://github.com/acme/mod.git?ref=v1.0.0|",
	})

	reqs, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reqs) != 0 {
		t.Errorf("Load() = %+v, want none", reqs)
	}
}

func TestLoadWithoutManifest(t *testing.T) {
	// A module tree that has never been initialised records nothing. That is
	// an absence of information, not a failure.
	reqs, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if reqs != nil {
		t.Errorf("Load() = %+v, want nil", reqs)
	}
}

func TestLoadRejectsCorruptManifest(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".terraform", "modules")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "modules.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(root); err == nil {
		t.Error("expected an error for a corrupt manifest")
	}
}

func TestRefOf(t *testing.T) {
	tests := []struct {
		source string
		want   string
	}{
		{"git::https://github.com/acme/mod.git?ref=v2.0.0", "v2.0.0"},
		{"git::https://github.com/acme/mod.git?ref=v2.0.0&depth=1", "v2.0.0"},
		{"git::https://github.com/acme/mod.git", ""},
		{"../local", ""},
	}

	for _, tc := range tests {
		t.Run(tc.source, func(t *testing.T) {
			if got := refOf(tc.source); got != tc.want {
				t.Errorf("refOf(%q) = %q, want %q", tc.source, got, tc.want)
			}
		})
	}
}

func TestShortSource(t *testing.T) {
	tests := []struct {
		source string
		want   string
	}{
		{"git::https://github.com/acme/terraform-azurerm-regions.git?ref=v2.0.0", "terraform-azurerm-regions"},
		{"registry.terraform.io/acme/vnet/azurerm", "azurerm"},
		{"", ""},
	}

	for _, tc := range tests {
		t.Run(tc.source, func(t *testing.T) {
			if got := shortSource(tc.source); got != tc.want {
				t.Errorf("shortSource(%q) = %q, want %q", tc.source, got, tc.want)
			}
		})
	}
}

func TestLabelFallsBackToModuleKey(t *testing.T) {
	r := Requirement{Module: "azure_region", Source: "", Ref: ""}
	if got := r.Label(); got != "azure_region" {
		t.Errorf("Label() = %q, want azure_region", got)
	}
}

func TestLoadReadsLocalSubmodulesOfVendoredModules(t *testing.T) {
	// A remote module calls its own ./sub, which holds the provider ceiling.
	// terraform get records the nested call with a local source and a Dir
	// under .terraform/modules, which the repository scan never reads (#13).
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	versions := func(constraint string) string {
		return `terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "` + constraint + `"
    }
  }
}
`
	}
	write(".terraform/modules/net/main.tf", "module \"sub\" {\n  source = \"./sub\"\n}\n")
	write(".terraform/modules/net/sub/versions.tf", versions("< 4.70.0"))
	write(".terraform/modules/net/sub/inner/versions.tf", versions(">= 4.10.0"))
	// A local module of the repository itself, called by the root; the
	// repository scan reports it, so Load must not report it again.
	write("modules/shared/versions.tf", versions("< 5.0.0"))
	write(".terraform/modules/modules.json", `{"Modules":[`+
		`{"Key":"","Source":"","Dir":"."},`+
		`{"Key":"net","Source":"git::https://github.com/acme/terraform-azurerm-net.git?ref=v1.2.0","Dir":".terraform/modules/net"},`+
		`{"Key":"net.sub","Source":"./sub","Dir":".terraform/modules/net/sub"},`+
		`{"Key":"net.sub.inner","Source":"./inner","Dir":".terraform/modules/net/sub/inner"},`+
		`{"Key":"shared","Source":"./modules/shared","Dir":"modules/shared"}]}`)

	reqs, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reqs) != 2 {
		t.Fatalf("got %d requirements, want the two nested submodules: %+v", len(reqs), reqs)
	}
	for _, r := range reqs {
		if r.Module != "net" || r.Ref != "v1.2.0" || r.Label() != "terraform-azurerm-net v1.2.0" {
			t.Errorf("nested requirement not attributed to the vendored parent: %+v (label %q)", r, r.Label())
		}
	}
	if got := Constraint(For(reqs, azurerm(t))); got != "< 4.70.0, >= 4.10.0" && got != ">= 4.10.0, < 4.70.0" {
		t.Errorf("Constraint() = %q, want both nested ceilings", got)
	}
}
