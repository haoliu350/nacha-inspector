# NACHA Inspector

Inspect fixed-width ACH records in VS Code, navigate between fields and their original positions, and generate synthetic test files with up to two million transactions. The Go engine uses [Moov ACH](https://github.com/moov-io/ach). Use generated files for testing only.

## Install on an Apple Silicon Mac

[Download NACHA Inspector 0.14.0 for macOS arm64](https://github.com/haoliu350/nacha-inspector/raw/refs/heads/main/nacha-extension/nacha-inspector-darwin-arm64-0.14.0.vsix). In VS Code 1.95 or later, open the Command Palette and run **Extensions: Install from VSIX...**. Select the downloaded file. The Go engine and Moov ACH are bundled.

## Build and test

Install Go 1.26 and Node.js 22 with npm. From the repository root, initialize the pinned Moov checkout and build the extension.

```sh
git submodule update --init --recursive
cd nacha-engine
go test ./...
cd ../nacha-extension
npm ci
npm run build
npm test
```

On Apple Silicon macOS, run `npm run package` from `nacha-extension` and install the resulting VSIX using **Extensions: Install from VSIX**. The package includes the native Go executable.

## Try it

Open [100 returns](nacha-engine/samples/100-returns.ach) or [100 NOCs](nacha-engine/samples/100-nocs.ach) with **NACHA: Inspect File**. Use **NACHA: Generate File** to create a new test file.

![Generator form](docs/generator-defaults.png)

- [VS Code commands and generation rules](nacha-extension/README.md)
- [Go engine and plan templates](nacha-engine/README.md)
- [Load test and benchmarks](load-test/README.md)

The large fixture is generated locally. Run `go run ./cmd/loadtest` from `nacha-engine` before running the extension tests to include the optional two-million-entry test.
