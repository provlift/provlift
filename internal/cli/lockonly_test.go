package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/provlift/provlift/internal/upgrade"
)

const lockOnlyFixture = `provider "registry.terraform.io/hashicorp/random" {
  version = "3.5.0"
}
`

func TestListReportsLockOnlyProvider(t *testing.T) {
	h := newHarness(t, map[string]string{".terraform.lock.hcl": fixtureLock + lockOnlyFixture})
	h.opts.jsonOut = true
	if err := h.run(t, newListCommand(h.opts), "--provider", "random"); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Providers []struct {
			Source     string `json:"source"`
			Constraint string `json:"constraint"`
			Locked     string `json:"locked"`
			Declared   string `json:"declared_at"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(h.stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Providers) != 1 {
		t.Fatalf("expected one lock-only provider: %s", h.stdout)
	}
	p := result.Providers[0]
	if p.Source != "registry.terraform.io/hashicorp/random" || p.Locked != "3.5.0" || p.Declared != "(lock only)" || p.Constraint != "" {
		t.Fatalf("unexpected provider: %+v", p)
	}

	h.stdout.Reset()
	h.opts.jsonOut = false
	if err := h.run(t, newListCommand(h.opts), "--provider", "random"); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"hashicorp/random", "3.5.0", "(lock only)"} {
		if !strings.Contains(h.stdout.String(), text) {
			t.Errorf("list missing %q: %s", text, h.stdout)
		}
	}
}

func TestCheckReportsLockOnlyProviderUpgrade(t *testing.T) {
	h := newHarness(t, map[string]string{".terraform.lock.hcl": fixtureLock + lockOnlyFixture})
	h.fake.versions = map[string][]string{"hashicorp/random": {"3.5.0", "3.6.0"}}
	h.opts.jsonOut = true
	if err := h.run(t, newCheckCommand(h.opts), "--provider", "random"); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Providers []struct {
			Source        string `json:"source"`
			Current       string `json:"current"`
			CurrentSource string `json:"current_source"`
			Latest        string `json:"latest"`
			Note          string `json:"note"`
		} `json:"providers"`
		Upgrades int `json:"upgrades_available"`
	}
	if err := json.Unmarshal(h.stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	// The row and its upgrade are shown, but nothing `upgrade` can do would
	// change them, so they are not counted.
	if len(result.Providers) != 1 || result.Upgrades != 0 {
		t.Fatalf("expected one provider and no counted upgrade: %s", h.stdout)
	}
	p := result.Providers[0]
	if p.Source != "registry.terraform.io/hashicorp/random" || p.Current != "3.5.0" || p.CurrentSource != "lock" ||
		p.Latest != "3.6.0" || !strings.Contains(p.Note, "required_providers") {
		t.Fatalf("unexpected provider status: %+v", p)
	}

	h.stdout.Reset()
	h.opts.jsonOut = false
	if err := h.run(t, newCheckCommand(h.opts), "--provider", "random"); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"hashicorp/random", "3.5.0", "3.6.0", "required_providers"} {
		if !strings.Contains(h.stdout.String(), text) {
			t.Errorf("check missing %q: %s", text, h.stdout)
		}
	}
}

func TestCheckExitCodeIgnoresLockOnlyProvider(t *testing.T) {
	h := newHarness(t, map[string]string{".terraform.lock.hcl": fixtureLock + lockOnlyFixture})
	h.fake.versions = map[string][]string{"hashicorp/random": {"3.5.0", "3.6.0"}}

	if err := h.run(t, newCheckCommand(h.opts), "--provider", "random", "--exit-code"); err != nil {
		t.Fatalf("a lock-only upgrade must not fail the gate: %v", err)
	}
}

func TestCheckDoesNotReportLockOnlyProviderDeclaredByChildModule(t *testing.T) {
	h := newHarness(t, map[string]string{
		"main.tf": `terraform {
  required_providers {
    github = {
      source  = "integrations/github"
      version = "~> 6.0"
    }
  }
}

module "child" {
  source = "./modules/child"
}
`,
		"modules/child/main.tf": `terraform {
  required_providers {
    random = {
      source  = "hashicorp/random"
      version = "3.5.0"
    }
  }
}
`,
		".terraform.lock.hcl": fixtureLock + lockOnlyFixture,
	})
	h.fake.versions = map[string][]string{"hashicorp/random": {"3.5.0", "3.6.0"}}
	h.opts.jsonOut = true

	if err := h.run(t, newCheckCommand(h.opts), "--provider", "random"); err != nil {
		t.Fatal(err)
	}

	var result struct {
		Providers []struct {
			Module string `json:"module"`
			Source string `json:"source"`
			Note   string `json:"note"`
		} `json:"providers"`
		Upgrades int `json:"upgrades_available"`
	}
	if err := json.Unmarshal(h.stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	// The child declares the provider, so the root has no lock-only entry to
	// report and only the child's requirement is left.
	if len(result.Providers) != 1 {
		t.Fatalf("expected only the child's requirement: %s", h.stdout)
	}
	p := result.Providers[0]
	if p.Module != "modules/child" || p.Source != "registry.terraform.io/hashicorp/random" || p.Note != "" {
		t.Fatalf("unexpected provider status: %+v", p)
	}
	if result.Upgrades != 1 {
		t.Fatalf("the child's own upgrade should still count: %s", h.stdout)
	}
}

func TestUpgradeSkipsLockOnlyProviderWithoutRegistryLookup(t *testing.T) {
	h := newHarness(t, map[string]string{".terraform.lock.hcl": fixtureLock + lockOnlyFixture})
	h.opts.jsonOut = true
	if err := h.run(t, newUpgradeCommand(h.opts), "--dry-run", "--provider", "random"); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Plan upgrade.Plan `json:"plan"`
	}
	if err := json.Unmarshal(h.stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Plan.Actions) != 0 || len(result.Plan.Skipped) != 1 ||
		result.Plan.Skipped[0].Source != "registry.terraform.io/hashicorp/random" ||
		!strings.Contains(result.Plan.Skipped[0].Reason, "required_providers") {
		t.Fatalf("expected actionable lock-only skip: %s", h.stdout)
	}
	if h.fake.calls != 0 {
		t.Fatalf("upgrade queried registry for an unmanaged provider: %v", h.fake.paths)
	}
}

func TestCheckDoesNotQueryIgnoredOrUnselectedLockOnlyProviders(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		config   string
		selector string
	}{
		{name: "ignored", config: "providers:\n  ignore: [hashicorp/random]\n", selector: "random"},
		{name: "unselected", selector: "missing"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			h := newHarness(t, map[string]string{
				".terraform.lock.hcl": fixtureLock + lockOnlyFixture,
				".provlift.yaml":      scenario.config,
			})
			if err := h.run(t, newCheckCommand(h.opts), "--provider", scenario.selector); err != nil {
				t.Fatal(err)
			}
			if h.fake.calls != 0 || strings.Contains(h.stdout.String(), "hashicorp/random") {
				t.Fatalf("unexpected lock-only result: paths=%v, output=%s", h.fake.paths, h.stdout)
			}
		})
	}
}
