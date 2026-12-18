.PHONY: desktop frontend icons release

frontend:
	go generate ./internal/bridge
	pnpm --dir cmd/desktop/frontend run build
	cp THIRD_PARTY_NOTICES.txt cmd/desktop/frontend/dist/

APP := bin/OCI Watch.app
icons:
	mkdir -p bin/Watch.iconset
	go run ./packaging/icons
	python3 packaging/resources.py

release: frontend icons
	bash packaging/release.sh

desktop: frontend icons
ifeq ($(shell uname -s),Darwin)
	mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources"
	cp bin/Watch.icns "$(APP)/Contents/Resources/"
	cp cmd/desktop/Info.plist "$(APP)/Contents/Info.plist"
	go build -mod=readonly -ldflags "-X main.development=true" -tags desktop -o "$(APP)/Contents/MacOS/oci-watch-desktop" ./cmd/desktop
	codesign --force --sign - "$(APP)"
	codesign --verify --strict "$(APP)"
	ln -sf "OCI Watch.app/Contents/MacOS/oci-watch-desktop" bin/oci-watch-desktop
else
	go build -mod=readonly -ldflags "-X main.development=true" -tags desktop -o bin/oci-watch-desktop ./cmd/desktop
endif
