.PHONY: build check benchmark

build:
	go build -trimpath -o bin/opendevops ./cmd/opendevops

check:
	go vet ./...
	go test -cover ./...

benchmark:
	go test -run '^$$' -bench . -benchmem ./internal/analysis
