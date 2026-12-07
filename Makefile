BINARY := build/led_gen
CONFIG ?= config/config.json

.PHONY: build test run clean

build:
	go build -o $(BINARY) ./cmd/led_gen

test:
	go test ./...

run: build
	@$(BINARY) $(CONFIG)

clean:
	rm -rf build output
