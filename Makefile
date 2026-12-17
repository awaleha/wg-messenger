APP=wgmsg

.PHONY: run build test race vet fmt demo-up demo-send demo-down

run:
	go run ./cmd/$(APP) $(ARGS)

build:
	go build -o bin/$(APP) ./cmd/$(APP)

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	go fmt ./...

demo-up:
	sudo ./examples/two-node-demo/demo-up.sh

demo-send:
	sudo ./examples/two-node-demo/demo-send.sh

demo-down:
	sudo ./examples/two-node-demo/demo-down.sh
