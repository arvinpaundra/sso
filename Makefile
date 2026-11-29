APP_NAME := sso
REST_PORT ?= 8000

setup:
	git config core.hooksPath .githooks

rest:
	go run . rest -p $(REST_PORT)

build:
	CGO_ENABLED=0 go build -o ./bin/$(APP_NAME) .

test:
	go test ./...

verify:
	bun scripts/verify.ts

.PHONY: setup rest build test verify
