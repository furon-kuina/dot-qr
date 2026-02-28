.PHONY: build clean serve test

build:
	GOOS=js GOARCH=wasm go build -o web/main.wasm ./wasm/
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" web/

clean:
	rm -f web/main.wasm web/wasm_exec.js

serve: build
	cd web && python3 -m http.server 8080

test:
	go test ./dotqr/...
