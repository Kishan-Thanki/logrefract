BINARY_NAME=logrefract
VERSION=1.0.0
LDFLAGS=-ldflags "-s -w -X main.version=$(VERSION)"

.PHONY: build install release clean test bench fmt vet lint check docker-build gen-perf

build:
	mkdir -p build
	go build $(LDFLAGS) -o build/$(BINARY_NAME) ./cmd/logrefract

install:
	go install $(LDFLAGS) ./cmd/logrefract

release:
	mkdir -p bin
	GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-amd64 ./cmd/logrefract
	GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o bin/$(BINARY_NAME)-darwin-amd64 ./cmd/logrefract
	GOOS=darwin GOARCH=arm64 go build $(LDFLAGS) -o bin/$(BINARY_NAME)-darwin-arm64 ./cmd/logrefract
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o bin/$(BINARY_NAME)-windows-amd64.exe ./cmd/logrefract
	cd bin && shasum -a 256 * > checksums.txt
docker-build:
	docker build --build-arg VERSION=$(VERSION) -t $(BINARY_NAME):$(VERSION) .

gen-perf:
	go run scripts/gen_perf_data.go

test:
	go test -v ./...

bench:
	go test -bench=. -benchmem -run=^$$ ./...

fmt:
	go fmt ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

check: fmt vet test

clean:
	rm -f $(BINARY_NAME) perf_1m.log bench_time.txt coverage.out
	rm -rf bin build
