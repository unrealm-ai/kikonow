.DEFAULT_GOAL := check

PACKAGE_DIR := Packages/KikoKit
PROJECT := KikoMac.xcodeproj
SCHEME := KikoMac
DERIVED_DATA := .build/DerivedData

.PHONY: generate icons test build run check open clean

generate:
	xcodegen generate

icons:
	xcrun swift scripts/generate-app-icon.swift

test:
	xcrun swift test --package-path $(PACKAGE_DIR)

build: $(PROJECT)
	xcodebuild -project $(PROJECT) -scheme $(SCHEME) -configuration Debug -destination 'platform=macOS' -derivedDataPath $(DERIVED_DATA) CODE_SIGN_IDENTITY="-" CODE_SIGNING_REQUIRED=NO build

run: build
	open $(DERIVED_DATA)/Build/Products/Debug/KIKO.app

$(PROJECT): project.yml
	xcodegen generate

check: generate test build

open: $(PROJECT)
	open $(PROJECT)

clean:
	rm -rf $(DERIVED_DATA) $(PACKAGE_DIR)/.build
