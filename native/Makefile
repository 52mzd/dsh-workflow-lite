# One desktop adapter, one build of WorkflowView and the upstream host.
NSGO := go run github.com/nsgo-dev/nsgo/cmd/nsgo@v0.7.0
DESKTOP := node ../desktop/scripts/package-go-studio.mjs
.NOTPARALLEL:
.PHONY: studio run check packages files mac windows linux web android ios ios-simulator projection check-projection

studio:
	node ../desktop/scripts/build-go-studio.mjs

run: studio
	go run .

check:
	cd ../desktop && npm run check:go-studio
	go vet -tags=upstream ./...

packages:
	$(DESKTOP)

files:
	$(DESKTOP) macos_arm64,macos_x64,windows_x64,windows_arm64,linux_x64,linux_arm64

mac:
	$(DESKTOP) macos_arm64,macos_x64

windows:
	$(DESKTOP) windows_x64,windows_arm64

linux:
	$(DESKTOP) linux_x64,linux_arm64

# These targets use the separately selectable native control experiment.
web ios:
	$(NSGO) build -target $@

android:
	$(NSGO) build -target android_arm64

ios-simulator:
	$(NSGO) build -target ios_simulator

projection:
	go generate ./internal/projection

check-projection:
	go test -count=1 -tags=upstream ./internal/projection
