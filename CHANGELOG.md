# Changelog

## [0.5.2](https://github.com/provlift/provlift/compare/v0.5.1...v0.5.2) (2026-12-29)


### Bug Fixes

* **registry:** honor retry hints and share provider lookups ([#127](https://github.com/provlift/provlift/issues/127)) ([f4a25af](https://github.com/provlift/provlift/commit/f4a25af426876e5fd0942d74fab18cb99b065cf4))

## [0.5.1](https://github.com/provlift/provlift/compare/v0.5.0...v0.5.1) (2026-12-06)


### Bug Fixes

* **depgraph:** read local submodules of vendored remote modules ([#122](https://github.com/provlift/provlift/issues/122)) ([eae6700](https://github.com/provlift/provlift/commit/eae670047b2acc87cbc2ce7174171114d8d61288))
* **discovery:** apply override files after primary files ([#124](https://github.com/provlift/provlift/issues/124)) ([11b869c](https://github.com/provlift/provlift/commit/11b869cb245911a9158d331a7858b906d9404e75))
* **upgrade:** skip providers whose registry lookup fails ([#123](https://github.com/provlift/provlift/issues/123)) ([b9d37d4](https://github.com/provlift/provlift/commit/b9d37d416ce1ea0dcd038e12891ac95bab20098e))

## [0.5.0](https://github.com/provlift/provlift/compare/v0.4.0...v0.5.0) (2026-11-23)


### Features

* report required_version and .terraform-version/.opentofu-version ([#116](https://github.com/provlift/provlift/issues/116)) ([f9e05cc](https://github.com/provlift/provlift/commit/f9e05ccbd9caf5ecd99c90483fdec4a0b974b7d6))


### Bug Fixes

* **config:** find .provlift.yaml above the scanned directory ([#115](https://github.com/provlift/provlift/issues/115)) ([06fff67](https://github.com/provlift/provlift/commit/06fff67190b918c6afd6bc92d70d36eea7af679c))
* **discovery:** read .tofu files when the binary is OpenTofu ([#117](https://github.com/provlift/provlift/issues/117)) ([96f07c3](https://github.com/provlift/provlift/commit/96f07c3faa25391800d017919697e7c527c2ea87))

## [0.4.0](https://github.com/provlift/provlift/compare/v0.3.1...v0.4.0) (2026-11-17)


### Features

* **drift:** respect providers.ignore, add --module, --roots-only and --fail-on ([#112](https://github.com/provlift/provlift/issues/112)) ([721d683](https://github.com/provlift/provlift/commit/721d683b1eec12237a61a3f73331912cbf9a1d09))


### Bug Fixes

* **check:** explain bare-name 404s and unreachable registries ([#111](https://github.com/provlift/provlift/issues/111)) ([696b93b](https://github.com/provlift/provlift/commit/696b93bc52004522a02b8746b40e61218f4a3dca))
* **security:** escape generated PR and workflow annotations ([#104](https://github.com/provlift/provlift/issues/104)) ([ffa25ec](https://github.com/provlift/provlift/commit/ffa25ece39919761cb4c916de919d8004fe566c7))

## [0.3.1](https://github.com/provlift/provlift/compare/v0.3.0...v0.3.1) (2026-11-16)


### Bug Fixes

* **check:** fail exit-code checks on registry lookup errors ([#62](https://github.com/provlift/provlift/issues/62)) ([12477e2](https://github.com/provlift/provlift/commit/12477e24d28fe48ddd4293e97f181c11a7cba747))
* **ci:** pass workflow expressions through step environment ([#102](https://github.com/provlift/provlift/issues/102)) ([12e249f](https://github.com/provlift/provlift/commit/12e249fcbb35c190b6bdad8768d27ef06889b223))
* **cli:** warn when PROVLIFT_TERRAFORM_BIN overrides explicit terraform.binary ([#93](https://github.com/provlift/provlift/issues/93)) ([#95](https://github.com/provlift/provlift/issues/95)) ([13c39de](https://github.com/provlift/provlift/commit/13c39decbbec54c13f7ba1ba5f6be4a6d18561ef))
* **discovery:** skip .terragrunt-cache and report terragrunt.hcl directories ([#46](https://github.com/provlift/provlift/issues/46)) ([#97](https://github.com/provlift/provlift/issues/97)) ([cc42791](https://github.com/provlift/provlift/commit/cc42791bc06370d51c8cc06f2852bd510955afb5))
* **release:** generate portable checksums and document verification ([#107](https://github.com/provlift/provlift/issues/107)) ([6685f45](https://github.com/provlift/provlift/commit/6685f45ef0215e939a8df69729cced5c23e7bc93))
* **upgrade:** report roots whose modules.json cannot be read after init ([#81](https://github.com/provlift/provlift/issues/81)) ([#101](https://github.com/provlift/provlift/issues/101)) ([c0deabe](https://github.com/provlift/provlift/commit/c0deabece28ace476caea15f59c04e0c61fde7a9))
* **version:** report the commit and date Go records for a build from a clone ([#106](https://github.com/provlift/provlift/issues/106)) ([37efe8c](https://github.com/provlift/provlift/commit/37efe8cc141cbe079e56e1f2102cfb290b3d21b4))

## [0.3.0](https://github.com/provlift/provlift/compare/v0.2.0...v0.3.0) (2026-11-08)


### Features

* **config:** lock linux_arm64 by default ([#80](https://github.com/provlift/provlift/issues/80)) ([4350036](https://github.com/provlift/provlift/commit/4350036eff26854b95fdfb4d567018ad5d5d4479))


### Bug Fixes

* **check:** stop calling a local module's ceiling external ([#94](https://github.com/provlift/provlift/issues/94)) ([d730c91](https://github.com/provlift/provlift/commit/d730c91280777363bf90e29e7a6b1cdc143e8510))
* **cli:** honor trusted Terraform binary from environment ([#90](https://github.com/provlift/provlift/issues/90)) ([4490459](https://github.com/provlift/provlift/commit/449045919875e85eadab198ba7f9b96b00c1e04b))
* **cli:** make module globs platform independent ([#63](https://github.com/provlift/provlift/issues/63)) ([aa4b769](https://github.com/provlift/provlift/commit/aa4b7694444dca18b419d49fc0bca4c4802fd00a))
* **examples:** avoid jq reserved word $module in explicit-target skip check ([#91](https://github.com/provlift/provlift/issues/91)) ([#91](https://github.com/provlift/provlift/issues/91)) ([4627033](https://github.com/provlift/provlift/commit/46270336c89a9cbc0919d17cb915aa8b86aab1a2))

## [0.2.0](https://github.com/provlift/provlift/compare/v0.1.2...v0.2.0) (2026-11-02)


### Features

* **upgrade:** pass --fs-mirror / --net-mirror to providers lock ([#78](https://github.com/provlift/provlift/issues/78)) ([4d3cfd9](https://github.com/provlift/provlift/commit/4d3cfd9092fc7f54932f6a78b3286f5de147d85f))
* **upgrade:** report module versions moved by init -upgrade ([#77](https://github.com/provlift/provlift/issues/77)) ([19184df](https://github.com/provlift/provlift/commit/19184dfd284cda7fdf6433e7a9a317e50cc96c75))


### Bug Fixes

* **check:** apply provider ceilings from repository-local modules to their callers ([#76](https://github.com/provlift/provlift/issues/76)) ([e23d1f5](https://github.com/provlift/provlift/commit/e23d1f5987e49102770914c85161dcf2a8b0ea48))
* **terraform:** pass fmt file names as ./-prefixed paths ([#71](https://github.com/provlift/provlift/issues/71)) ([493d5ef](https://github.com/provlift/provlift/commit/493d5ef5c8d83a39a57482cef2917921ecc1fa7d))
* **upgrade:** format only the edited files after an upgrade ([#68](https://github.com/provlift/provlift/issues/68)) ([db55311](https://github.com/provlift/provlift/commit/db55311dbc19c4bc3a5fc063bf9f83d26d8bb5e0)), closes [#16](https://github.com/provlift/provlift/issues/16)

## [0.1.2](https://github.com/provlift/provlift/compare/v0.1.1...v0.1.2) (2026-10-31)


### Bug Fixes

* **upgrade:** reject unpublished explicit versions ([#64](https://github.com/provlift/provlift/issues/64)) ([e535322](https://github.com/provlift/provlift/commit/e535322781edc27ab27b80486384a40bb8312f9f))

## [0.1.1](https://github.com/provlift/provlift/compare/v0.1.0...v0.1.1) (2026-10-31)


### Bug Fixes

* **hcledit:** only recover backups provlift recorded ([#58](https://github.com/provlift/provlift/issues/58)) ([93c1e49](https://github.com/provlift/provlift/commit/93c1e49ba70c260410b8cd05e689c30791707ffc))
* **upgrade:** read constraints the way Terraform does ([#59](https://github.com/provlift/provlift/issues/59)) ([91ac92b](https://github.com/provlift/provlift/commit/91ac92b88f91ce2857ff67bbd260f2f77cb63807))

## 0.1.0 (2026-10-31)

First public release.

### Features

* `list`, `check`, `drift`, `upgrade` and `validate` commands for Terraform and OpenTofu provider requirements across every module in a repository.
* Works with any provider in the public Terraform registry, the OpenTofu registry, or a private registry (`TF_TOKEN_*`, `.terraformrc`, `credentials.tfrc.json`).
* OpenTofu support: with `terraform.binary: tofu` (or `--terraform-binary tofu`), sources without a hostname resolve to `registry.opentofu.org`, matching OpenTofu's lock files.
* Constraint rewrites that preserve formatting and comments, honour module dependency ceilings, and gate major or breaking upgrades behind explicit acknowledgement.
* Lock files are always regenerated by Terraform/OpenTofu (`init -upgrade` → `providers lock` per platform → `validate`), never written directly.
* Provider-agnostic GitHub Actions examples that raise one reviewable pull request per provider.
