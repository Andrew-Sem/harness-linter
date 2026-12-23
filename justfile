default:
    @just --list

check: lint test

fmt:
    gofmt -w .

lint:
    test -z "$(gofmt -l .)" || (gofmt -l . && exit 1)
    go vet ./...
    go run ./cmd/harnesslint .

fix:
    go run ./cmd/harnessfix .

test:
    go test -race -count=1 ./...

spec pattern="":
    go test -count=1 -v -run {{quote(pattern)}} ./specs/...

fuzz time="5s":
    go test -fuzz=FuzzLintAndFixInvariants -fuzztime={{time}} ./specs
    go test -fuzz=FuzzMarkdownAndLinks -fuzztime={{time}} ./specs
    go test -fuzz=FuzzRepoHygieneAndMachinePaths -fuzztime={{time}} ./specs

mutate file="":
    go run ./scripts/mutate.go -file {{quote(file)}}

build:
    go build ./cmd/...

build-npm:
    node ./scripts/build-npm-packages.mjs
