BINARY_NAME=dock-trim
BIN_DIR=bin

.PHONY: all build run test clean lint init-config

all: build

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(BINARY_NAME) ./cmd/dock-trim

run: build
	./$(BIN_DIR)/$(BINARY_NAME) analyze

test:
	go test -v -race ./...

init-config: build
	./$(BIN_DIR)/$(BINARY_NAME) init-config dock-trim.yaml

clean:
	rm -rf $(BIN_DIR)
