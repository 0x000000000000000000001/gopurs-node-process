# gopurs-node-process

Go adaptation of the `Node.Process` and `Node.Platform` PureScript library
(`purescript-node-process`). The public API is in `src/Node/`; the sibling `.go`
file supplies the Go FFI backed by Go's `os`, `os/signal`, `runtime`, and
`syscall` packages alongside `Node.EventEmitter` and `Node.Stream`, and the
`.js` file keeps JavaScript FFI parity.

## Local Go development

This checkout is part of the gopurs library family. Use the
[local Go development guide](../gopurs/README.md#develop-one-library-locally)
for toolchain setup, sibling dependencies, Spago configuration (`spago.yaml`),
and Go commands. Run the PureScript test suite (`Test.Main`) and the standalone
`execArgv` regression with:

```sh
./bin/test
./bin/test --dev
```

## Native process arguments

`execArgv :: Effect (Array String)` returns `[]` on the Go target. Its
[Node.js contract](https://nodejs.org/api/process.html#processexecargv)
describes options for the Node engine, such as `--no-warnings`; a compiled
Go executable has no Node engine or interpreter options to report. This is
an empty set of engine options, not a fallback for a failed operation.

Use `argv` for the native executable name followed by its application
arguments. Passing `--no-warnings` to that executable leaves it in `argv`;
it does not become an engine option. `NODE_OPTIONS`, Go build flags, and Go
runtime environment variables are not included in `execArgv`.

The JavaScript FFI retains the Node contract and returns a copy of
`process.execArgv`. The standalone native regression compiles a PureScript
caller in release and dev profiles, checks repeated calls, and preserves
application arguments that resemble Node options:

```sh
node --test test/exec-argv-native.test.mjs
```

## Overview

The Node.js global `process` object in PureScript.

## Documentation

Module documentation is [published on Pursuit](https://pursuit.purescript.org/packages/purescript-node-process).
