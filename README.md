# PLAIN

PLAIN (Programming Language Allowing Implementation Neatly) is a statically typed,
BASIC-inspired language compiled to custom bytecode and run by a stack-based
virtual machine. Its syntax and batteries-included library are aimed at readable
scripts and small applications.

> PLAIN is a working-title backronym.

## Project status

PLAIN is under active development. The core language, compiler, VM, REPL, and
**21 standard-library modules** are implemented. The modules occupy registry
slots `0` through `20`; additional modules remain planned, reserved, or under
consideration. See the [language](docs/SPECIFICATION-PLAIN-language.md) and
[standard library](docs/SPECIFICATION-PLAIN-libraries.md) specifications for
the current behavior and API details.

Implemented language features include:

- Explicitly typed variables, functions, closures, recursion, and receiver functions.
- `If`, `Select Case`, `While`, range-based `For`, collection iteration with
  `For ... In`, `Break`, and `Continue`.
- `List`, ordered immutable `Map`, user-defined `Struct`, and resource handle
  types such as `Database`, `Transaction`, and `XMLNode`.
- A command-line runner and interactive REPL with buffered program mode and
  immediate direct mode.

### Standard-library status

The registry is shown alphabetically here; active modules are implemented.
Function signatures and behavior are maintained in the
[standard library reference](docs/SPECIFICATION-PLAIN-libraries.md).

| Module | Status | Purpose |
|---|---|---|
| Canvas | Reserved | 2D drawing |
| Console | Active | Terminal input and output |
| CSV | Active | Delimited tabular data |
| Database | Active | Embedded SQLite persistence |
| Debugging | Active | Runtime inspection |
| Decimal | Active | Decimal rounding and formatting |
| Email | Candidate | SMTP messaging |
| Environment | Active | Process environment and paths |
| File | Active | Whole-file text and byte I/O |
| Forms | Active | Native desktop GUI |
| Image | Planned | Raster image operations |
| Input | Planned | Keyboard and pointer input |
| JSON | Active | JSON encoding and traversal |
| List | Active | Ordered immutable collections |
| Locale | Active | Locale-aware presentation |
| Log | Active | Structured application logging |
| Map | Active | Ordered immutable key-value collections |
| Math | Active | Numeric and statistical operations |
| Network | Active | HTTP client |
| PDF | Planned | PDF generation and reading |
| Random | Active | Pseudorandom values |
| Sound | Planned | Audio playback |
| String | Active | Text and conversion |
| Struct | Active | Record reflection and conversion |
| System | Active | Process control and runtime error handling |
| Testing | Active | Assertions and runtime-fault checks |
| Time | Active | Timestamps, formatting, and delays |
| XML | Active | XML parsing, querying, and serialization |

SQLite uses `modernc.org/sqlite` without CGo and enables WAL for file-backed
databases. XML parsing rejects DTDs and does not resolve external entities.

## Quick start

Run a PLAIN source file:

```sh
go run ./cmd/plain examples/auto/json.plain
```

Run the Go test suite:

```sh
go test ./...
```

Build Linux and Windows x86-64 binaries and the VS Code VSIX package:

```sh
make build
```

The build is configured with `CGO_ENABLED=0`; artifacts are written to `dist/`
and `support/plain-vscode/plain-syntax-0.1.0.vsix`. Pushing a version tag in
the form `v1.2.3` creates a GitHub release with the Linux and Windows binaries.

### Example

```plain
Var values As List = [1, 2, 3]
Var total As Numeric = 0

For value In values
    total = total + value
End For

Console.PrintLine("Total: " + String.FromNumeric(total))
```

## Interactive REPL

Start the REPL by running PLAIN without a source-file argument:

```sh
go run ./cmd/plain
```

In program mode, statements are buffered until `run`. Prefix a line with `!`
to evaluate it immediately without changing the buffer. Commands include
`help`, `new`, `list`, `run`, `edit <line>`, `save <file>`, `load <file>`,
and `exit`/`quit`.

## Editor support

The `support/` directory contains syntax support for TextMate-compatible
editors, Vim/Neovim, Visual Studio Code, and Zed.

- **TextMate:** `support/plain.tmLanguage.json` is the shared grammar.
- **Vim/Neovim:** Copy `support/plain-vim/` into your Vim runtime path.
- **VS Code:** Open `support/plain-vscode/` as an extension development host,
  or install the VSIX built by `make build`. To rebuild only the package, run
  `python3 support/plain-vscode/build_vsix.py`.
- **Zed:** The extension configuration is in `support/plain-zed/`. To
  regenerate its Tree-sitter parser without Node.js, run
  `tree-sitter generate --js-runtime native` from
  `support/plain-zed/tree-sitter-plain`.

## Project layout

```text
cmd/plain/       CLI runner and REPL
pkg/             Lexer, parser, compiler, bytecode, runtime values, VM, modules
examples/        Language samples and runnable module examples/tests
docs/            Language, VM, architecture, and standard-library references
support/          TextMate, Vim, VS Code, and Zed integrations
```

## Documentation

- [Language specification](docs/SPECIFICATION-PLAIN-language.md)
- [Standard library reference and roadmap](docs/SPECIFICATION-PLAIN-libraries.md)
- [Technical design guide](docs/SPECIFICATION-PLAIN-technical-design-guide.md)
- [Virtual machine specification](docs/SPECIFICATION-PLAIN-vm.md)

This project has been developed with AI assistance.
