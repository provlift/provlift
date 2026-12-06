package discovery

import (
	"strings"
	"testing"
)

const primaryAzurerm = `terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 4.65"
    }
  }
}
`

const overrideAzurerm = `terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 4.81"
    }
  }
}
`

func TestScanOverrideFileReplacesPrimaryDeclaration(t *testing.T) {
	for _, name := range []string{"override.tf", "x_override.tf", "a_override.tf"} {
		t.Run(name, func(t *testing.T) {
			inv := scanFiles(t, map[string]string{
				"main.tf": primaryAzurerm,
				name:      overrideAzurerm,
			})
			if len(inv.Modules) != 1 {
				t.Fatalf("modules = %+v", inv.Modules)
			}
			for _, d := range inv.Diagnostics {
				if strings.Contains(d.Summary, "declared more than once") {
					t.Fatalf("override reported as a duplicate: %+v", d)
				}
			}
			reqs := inv.Modules[0].Requirements
			if len(reqs) != 1 {
				t.Fatalf("requirements = %+v", reqs)
			}
			got := reqs[0]
			if got.Constraint != "~> 4.81" || got.ConstraintPos.File != name || got.ConstraintPos.Line != 5 {
				t.Fatalf("effective requirement = %q at %s:%d, want ~> 4.81 at %s:5",
					got.Constraint, got.ConstraintPos.File, got.ConstraintPos.Line, name)
			}
			if !strings.HasSuffix(got.FilePath, name) || got.VersionRange == nil {
				t.Fatalf("edits would not target the override: file=%s range=%v", got.FilePath, got.VersionRange)
			}
		})
	}
}

func TestScanOverrideFilesApplyInNameOrder(t *testing.T) {
	inv := scanFiles(t, map[string]string{
		"main.tf":       primaryAzurerm,
		"a_override.tf": strings.Replace(overrideAzurerm, "~> 4.81", "~> 4.70", 1),
		"override.tf":   overrideAzurerm,
	})
	reqs := inv.Modules[0].Requirements
	if len(reqs) != 1 || reqs[0].Constraint != "~> 4.81" || reqs[0].ConstraintPos.File != "override.tf" {
		t.Fatalf("requirements = %+v", reqs)
	}
}

func TestScanOverrideFileCanAddProvider(t *testing.T) {
	inv := scanFiles(t, map[string]string{
		"main.tf":     "terraform {}\n",
		"override.tf": overrideAzurerm,
	})
	reqs := inv.Modules[0].Requirements
	if len(reqs) != 1 || reqs[0].Constraint != "~> 4.81" {
		t.Fatalf("requirements = %+v", reqs)
	}
}

func TestScanStillWarnsOnDuplicatePrimaryDeclarations(t *testing.T) {
	inv := scanFiles(t, map[string]string{
		"a.tf": primaryAzurerm,
		"b.tf": overrideAzurerm,
	})
	reqs := inv.Modules[0].Requirements
	if len(reqs) != 1 || reqs[0].Constraint != "~> 4.65" || reqs[0].ConstraintPos.File != "a.tf" {
		t.Fatalf("requirements = %+v", reqs)
	}
	found := false
	for _, d := range inv.Diagnostics {
		found = found || strings.Contains(d.Summary, `provider "azurerm" declared more than once`)
	}
	if !found {
		t.Fatalf("duplicate warning missing: %+v", inv.Diagnostics)
	}
}

func TestScanSkipsProvliftOverrideFile(t *testing.T) {
	inv := scanFiles(t, map[string]string{
		"main.tf":            primaryAzurerm,
		ProvliftOverrideFile: strings.Replace(overrideAzurerm, "~> 4.81", "4.90.0", 1),
	})
	reqs := inv.Modules[0].Requirements
	if len(reqs) != 1 || reqs[0].Constraint != "~> 4.65" || reqs[0].ConstraintPos.File != "main.tf" {
		t.Fatalf("requirements = %+v", reqs)
	}
}

func TestIsOverrideFile(t *testing.T) {
	cases := map[string]bool{
		"override.tf":       true,
		"x_override.tf":     true,
		"override.tofu":     true,
		"net_override.tofu": true,
		"main.tf":           false,
		"overrides.tf":      false,
		"xoverride.tf":      false,
		"override.tf.json":  false,
		"x_override.tf.bak": false,
	}
	for name, want := range cases {
		if got := isOverrideFile(name); got != want {
			t.Errorf("isOverrideFile(%q) = %v, want %v", name, got, want)
		}
	}
}
