BINARY := build/led_gen
BOT_BINARY := build/led_bot
PLAYER_BINARY := build/led_player
CONFIG ?= config/config.json

.PHONY: build build-bot bot build-player player test run clean

build:
	go build -o $(BINARY) ./cmd/led_gen

build-bot:
	go build -o $(BOT_BINARY) ./cmd/led_bot

bot: build-bot
	@$(BOT_BINARY) $(CONFIG)

build-player:
	go build -o $(PLAYER_BINARY) ./cmd/led_player

player: build-player
	@$(PLAYER_BINARY) $(CONFIG)

test:
	go test ./...

run: build
	@$(BINARY) $(CONFIG)

clean:
	rm -rf build output
