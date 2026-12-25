SDK_SOURCE ?=
GENERATOR = python3 cmd/sdkgen/main.py $(if $(SDK_SOURCE),--source "$(SDK_SOURCE)")

.PHONY: generate sync check-generated check test example changelog-check changelog-sync release-notes

generate:
	$(GENERATOR)

sync:
	python3 cmd/sdkgen/sync.py

check-generated:
	$(GENERATOR) --check

check:
	go mod tidy -diff
	@unformatted=$$(find . -type d -name '.*' ! -name . -prune -o -type f -name '*.go' -exec gofmt -l {} +) || exit 1; \
	if [ -n "$$unformatted" ]; then echo "$$unformatted"; exit 1; fi
	go build -mod=readonly ./...
	go vet ./...
	$(MAKE) test

test:
	go test -race -count=1 ./...

example:
	go run ./examples/quickstart
	go run ./examples/message

changelog-check:
	@python3 scripts/release_changelog.py staged

changelog-sync:
	@python3 scripts/release_changelog.py sync

release-notes:
	@python3 scripts/release_changelog.py notes --tag "$$TAG"
