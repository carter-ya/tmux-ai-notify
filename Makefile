.PHONY: build test install uninstall dist

build:
	go build -trimpath -o bin/tmux-notify .

test:
	go test ./...

install:
	./install.sh $(ARGS)

uninstall:
	./uninstall.sh $(ARGS)

dist:
	./package.sh
