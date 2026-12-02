default: help

[group("misc")]
help:
  @just --list

alias ut := unit-test
[group("ci")]
unit-test path="./...":
  @go test {{path}}

[group("ci")]
bench path="./..." pattern=".":
  @go test -run '^$' -benchmem -bench {{pattern}} {{path}}

# go test -fuzz runs one target at a time, so run each in turn.
[group("ci")]
fuzz time="10s" pattern="^Fuzz":
  @for target in $(go test -list '{{pattern}}' . | grep '^Fuzz'); do \
    echo "fuzz: $target"; \
    go test -run '^$' -fuzz "^$target\$" -fuzztime {{time}} . || exit 1; \
  done

[group("ci")]
lint:
  @golangci-lint run -c .golangci.yaml

alias ut-cov := unit-test-coverage
[group("ci")]
unit-test-coverage path="./..." *args="":
    @go test {{path}} {{args}} -cover -coverprofile=coverage.out

[group("ci")]
fmt path="./...":
  @go fmt {{path}}

[group("ci")]
fmt-check:
  @out=$(gofmt -l .); [ -z "$out" ] || { echo "$out"; echo "gofmt: run 'just fmt'" >&2; exit 1; }

[group("ci")]
vuln path="./...":
  @govulncheck {{path}}

[group("develop")]
hooks:
  @git config core.hooksPath .githooks
