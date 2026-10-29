# Each binary is rebuilt only when a file it depends on has changed:
# cmd/aws-<tool>-tui imports internal/<tool without hyphens>, which imports
# internal/ui; the aws-tui wrapper imports every tool. Run `make -j` to
# build the outdated binaries in parallel.
TOOLS := parameter-store secrets-manager ecs security-group ec2 route53 cloudwatch-logs codepipeline codebuild
BINS := $(foreach t,$(TOOLS),dist/aws-$(t)-tui) dist/aws-tui

# Non-test Go sources in the given directories.
gosrc = $(filter-out %_test.go,$(wildcard $(addsuffix /*.go,$(1))))

COMMON_DEPS := go.mod go.sum $(call gosrc,internal/ui)

.PHONY: build
build: $(BINS)

.SECONDEXPANSION:
dist/aws-%-tui: $$(call gosrc,cmd/aws-$$*-tui internal/$$(subst -,,$$*)) $(COMMON_DEPS)
	go build -o $@ ./cmd/aws-$*-tui

dist/aws-tui: $(call gosrc,cmd/aws-tui $(wildcard internal/*)) go.mod go.sum
	go build -o $@ ./cmd/aws-tui

.PHONY: clean
clean:
	rm -f $(BINS)

.PHONY: install
install:
	go install github.com/takaishi/aws-tui/cmd/...

.PHONY: test
test:
	go test -race ./...

# Regenerate CREDITS (dependency license notices).
# go-localereader ships no license file in its tagged module, so its
# upstream MIT license is kept in .credits-extra and appended manually.
.PHONY: credits
credits:
	go run github.com/Songmu/gocredits/cmd/gocredits@latest -skip-missing -w .
	cat .credits-extra >> CREDITS

# Fail if a dependency linked into the binaries has a forbidden/unknown license.
.PHONY: license-check
license-check:
	go run github.com/google/go-licenses@latest check ./cmd/...
