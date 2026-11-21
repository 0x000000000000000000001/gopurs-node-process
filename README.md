# gopurs-node-process

## Local Go development

This checkout is part of the gopurs library family. Use the
[local Go development guide](../gopurs/README.md#develop-one-library-locally)
for toolchain setup, sibling dependencies, Spago configuration and Go commands.
The existing npm, Bower and Dhall commands below retain their JavaScript or
upstream roles.

## Native process arguments

`execArgv :: Effect (Array String)` returns `[]` on the Go target. Its
[Node.js contract](https://nodejs.org/api/process.html#processexecargv)
describes options for the Node engine, such as `--no-warnings`; a compiled
Go executable has no Node engine or interpreter options to report. This is
an empty set of engine options, not a fallback for a failed operation.

Use `argv` for the native executable name followed by its application
arguments. Passing `--no-warnings` to that executable leaves it in `argv`;
it does not become an engine option. `NODE_OPTIONS`, Go build flags and Go
runtime environment variables are not included in `execArgv`.

The JavaScript FFI retains the Node contract and returns a copy of
`process.execArgv`. The native regression compiles a real PureScript caller
in release and dev, checks repeated calls, and preserves application
arguments that resemble Node options:

```sh
node --test test/exec-argv-native.test.mjs
```

Run this from a development checkout with the sibling compiler and library
ports available. `GOPURS_PURS` can select the matching typed frontend;
`GOPURS_TEST_MODES=js` or `native-parallel` selects one compiler host.


[![Latest release](http://img.shields.io/github/release/purescript-node/purescript-node-process.svg)](https://github.com/purescript-node/purescript-node-process/releases)
[![Build status](https://github.com/purescript-node/purescript-node-process/workflows/CI/badge.svg?branch=master)](https://github.com/purescript-node/purescript-node-process/actions?query=workflow%3ACI+branch%3Amaster)
[![Pursuit](https://pursuit.purescript.org/packages/purescript-node-process/badge)](https://pursuit.purescript.org/packages/purescript-node-process)

The Node.js global `process` object in PureScript.

## Installation

```
spago install node-process
```

## Documentation

Module documentation is [published on Pursuit](http://pursuit.purescript.org/packages/purescript-node-process).
