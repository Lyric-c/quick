BINARY := quick.exe
DIST_DIR := dist
WINDRES ?= x86_64-w64-mingw32-windres

.PHONY: all build debug release test vet icon package clean

all: build

build:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" -o $(BINARY) .

debug:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o $(BINARY) .

release: build

test:
	go test -count=1 -timeout=30s -v ./...

vet:
	GOOS=windows go vet ./...

icon:
	go run ./tools/genicon
	$(WINDRES) -O coff -F pe-x86-64 -i winres/app.rc -o rsrc_windows_amd64.syso

package: release
	rm -rf $(DIST_DIR)
	mkdir -p $(DIST_DIR)
	cp $(BINARY) README.md $(DIST_DIR)/
	cd $(DIST_DIR) && (command -v zip >/dev/null 2>&1 && zip -q quick-windows-amd64.zip $(BINARY) README.md || python3 -m zipfile -c quick-windows-amd64.zip $(BINARY) README.md)

clean:
	rm -rf $(BINARY) app.exe $(DIST_DIR)
