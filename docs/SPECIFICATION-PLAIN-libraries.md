# PLAIN Standard Library Specification

This document describes the active standard library and proposes a complete direction for planned modules. It is a design specification: entries marked **Proposed** are not promises of current runtime support. No functions are implemented by this document.

PLAIN aims for a readable, modern BASIC-like language with batteries-included tools for scripts, data processing, and desktop utilities. Classic BASIC names remain available where useful; modern aliases make intent clear. Calls use module dot notation, such as `Console.Clear()`.

## Conventions

- `name` in a signature is required. `[name]` is optional. `...` means a variable number of arguments.
- Lists use 1-based indices. Unless noted, string positions count Unicode code points.
- Functions that create or transform Lists, Maps, and Structs return a new value and do not mutate their inputs.
- Equality is type-sensitive: scalar values compare by value; Lists, Maps, and Structs compare recursively by value, independent of Map entry or Struct field order; functions, closures, built-ins, and iterators compare by identity.
- Runtime errors are raised for invalid arguments unless a return behavior is specified.
- The signatures and return descriptions below define the accepted API direction. **Active** marks functions documented as implemented; **Proposed** marks names accepted for a planned addition that is not implemented yet.
- Function names are listed alphabetically in each module. Each alias appears in its own alphabetical position and redirects to its canonical function with “See `FunctionName`.” The canonical spelling is stated in that redirect.

### Module registry

Modules are global Struct namespaces registered at compile time and bound to low-index VM global slots. Slots `0..29` are reserved for standard modules; user globals begin at slot `30`.

| Module | Status | Slot | Role |
|---|---|---:|---|
| Canvas | Reserved | — | 2D drawing |
| Console | Active | 1 | Terminal input and output |
| CSV | Active | 12 | Delimited tabular data |
| Database | Active | 15 | Embedded SQLite persistence |
| Debugging | Active | 18 | Runtime inspection |
| Decimal | Active | 9 | Decimal rounding and formatting |
| Email | Candidate | — | SMTP messaging |
| Environment | Active | 10 | Process environment and paths |
| File | Active | 7 | Whole-file text and byte I/O |
| Forms | Active | 21 | Native desktop GUI |
| Image | Planned | — | Raster image operations |
| Input | Planned | — | Keyboard and pointer input |
| JSON | Active | 13 | JSON encoding and traversal |
| List | Active | 2 | Ordered immutable collections |
| Locale | Active | 20 | Locale-aware presentation |
| Log | Active | 19 | Structured application logging |
| Map | Active | 11 | Ordered immutable key-value collections |
| Math | Active | 5 | Numeric and statistical operations |
| Network | Active | 16 | HTTP client |
| PDF | Planned | — | PDF generation and reading |
| Random | Active | 6 | Pseudorandom values |
| Sound | Planned | — | Audio playback |
| String | Active | 3 | Text and conversion |
| Struct | Active | 4 | Record reflection and conversion |
| System | Active | 0 | Process, execution, error handling |
| Testing | Active | 14 | Script assertions and runtime-fault checks |
| Time | Active | 8 | Timestamps, formatting, delays |
| XML | Active | 17 | XML parsing, querying, serialization |

## Modules

Modules are listed alphabetically; each heading identifies its implementation status and registry slot.

### Canvas — Reserved

Lightweight 2D drawing for games and visual output. Concise graphics names remain canonical; descriptive `Draw*` spellings are aliases.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Box(x1, y1, x2, y2, color)` | corners and color | Draws rectangle. Fill/outline mode to specify. |
| `Circle(x, y, radius, color)` | center, non-negative radius, color | Draws circle. |
| `Clear([color])` | optional fill color | Clears canvas. |
| `Cls([color])` | optional fill color | See `Clear([color])`. |
| `Create(width, height)` | positive pixel dimensions | Canvas handle. |
| `DrawCircle(...)` | center, non-negative radius, color | See `Circle(x, y, radius, color)`. |
| `DrawRectangle(...)` | corners and color | See `Box(x1, y1, x2, y2, color)`. |
| `Fill(color)` | color | Fills canvas. |
| `Line(x1, y1, x2, y2, color)` | endpoints and color | Draws line; returns `None`. |
| `Point(x, y, color)` | coordinate and color | Sets one pixel. |
| `SetPixel(...)` | coordinate and color | See `Point(x, y, color)`. |

### Console — Active, slot 1

Terminal input, output, cursor, and text color. `Clear` is the readable name for classic `Cls`.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Clear()` | None | Clears terminal and resets cursor position. |
| `Cls()` | None | See `Clear()`. |
| `CursorTo(row, col)` *(Proposed)* | 1-based row and column | Moves the terminal cursor. |
| `HideCursor()` *(Proposed)* | None | Hides terminal cursor. |
| `Input(prompt)` | `prompt`: text to display | Reads and returns one line from standard input. |
| `Print(text)` | value to display | Writes text without a newline. |
| `PrintLine(text)` | value to display | Writes text followed by a newline. |
| `ResetColor()` *(Proposed)* | None | Restores terminal default colors. |
| `SetColor(foreground, background)` *(Proposed)* | color names or supported color values | Sets text and background colors. Accepted color representation to be specified. |
| `ShowCursor()` *(Proposed)* | None | Shows terminal cursor. |
| `WriteLine(text)` | value to display | See `PrintLine(text)`. |

### CSV — Active, slot 12

In-memory delimited text parsing and generation. `Parse` returns row Lists by default, or row Structs when `Header` is true; parsed fields are always Strings, with no type inference. `Stringify` accepts homogeneous row Lists or Structs. Struct fields are written in sorted key order for deterministic output; setting `Header` writes those field names as the first record. Options are a Map with optional `Delimiter` (one non-quote, non-line-break character) and `Header` (Boolean). Unknown options and invalid option types are errors. Parsing uses strict CSV quoting, ignores blank lines, preserves uneven rows without headers, and requires every data row to match the header width when headers are enabled. Empty or duplicate headers are errors. Stringify writes LF record endings, serializes `None` as an empty field, and accepts only scalar field values.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Parse(text [, options])` | CSV text and optional Map options | List of row Lists, or row Structs when `Header` is true. Malformed CSV raises an error. |
| `Read(text [, options])` | CSV text and optional Map options | See `Parse(text [, options])`. |
| `Stringify(rows [, options])` | List of row Lists or Structs and optional Map options | CSV text. Struct rows require identical field sets; `Header` emits sorted field names. |
| `Write(rows [, options])` | List of row Lists or Structs and optional Map options | See `Stringify(rows [, options])`. |

### Database — Active, slot 15

Embedded SQLite access with explicit connection and transaction lifetimes. Parameter binding must be the default for values.

The CGo-free `modernc.org/sqlite` driver supports `:memory:` and file-backed SQLite databases. File-backed databases use WAL journaling by default; in-memory databases use SQLite's memory journal mode. Bound parameters support String, Numeric, Boolean, and None. Query returns row Structs and does not infer application types from declared column types: `NULL` maps to `None`, text maps to String, and integer/real values map to Numeric. BLOB results and composite parameters are rejected. Numeric values remain IEEE 754 `float64`, so large SQLite integers can lose precision. Connection and transaction handles are explicit values; transactions can be used with Query/Execute and must be committed or rolled back. SQL errors include the operation and preserve the underlying SQLite message.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `BeginTx(db)` | database handle | Transaction handle. |
| `Close(db)` | database handle | Closes connection. |
| `Commit(tx)` | transaction handle | Commits and closes transaction. |
| `Connect(path)` | database path or `":memory:"` | See `Open(path)`. |
| `Execute(dbOrTx, sql, params...)` | Database or Transaction handle, statement, bound parameters | Struct with rows affected and inserted ID where applicable. |
| `Open(path)` | database path or `":memory:"` | Database handle. |
| `Query(dbOrTx, sql, params...)` | Database or Transaction handle, query, bound parameters | List of row Structs. Duplicate column names and BLOB results raise errors. |
| `Rollback(tx)` | transaction handle | Rolls back and closes transaction. |

`Execute` accepts either a Database or Transaction handle and returns a Struct with `RowsAffected` (Numeric) and `LastInsertID` (Numeric, or None when unavailable). Parameters are passed positionally using SQLite `?` placeholders. `Close` closes only a Database handle; use Commit or Rollback to end each transaction.

### Debugging — Active, slot 18

Inspection helpers for interactive development. Diagnostics are disabled by default, write to stderr when enabled, and never write to normal program output. Composite values are formatted deterministically, with Struct fields sorted and Map entries in insertion order. All functions return None.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Dump(...)` | any value and optional label | See `Inspect(value [, label])`. |
| `Inspect(value [, label])` | any value and optional label | Writes readable representation to diagnostic output. |
| `SetEnabled(enabled)` | Boolean | Enables or disables diagnostics. |
| `Trace(message)` | String | Writes trace message when tracing is enabled. |

### Decimal — Active, slot 9

Rounding and fixed-place text formatting for Numeric values. Values remain IEEE 754 `float64`; this is not fixed-point arithmetic.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Format(value, places)` | Numeric and integer places from `0` through `1000` | String with exactly the requested digits after decimal point. |
| `Round(value, places)` | Numeric and integer places from `-308` through `308` | Rounded Numeric; negative places round tens, hundreds, and so on. |

### Email — Candidate

SMTP email composition and sending. Credential storage, TLS, timeouts, and attachment size limits require explicit design.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `AttachFile(message, filePath)` | message and path | New/updated message with attachment. |
| `ConfigureSMTP(host, port [, username, password])` | server and credentials | Configures sender; prefer a separate credential provider. |
| `CreateMessage(to, subject, body [, options])` | recipients, subject, body, optional metadata | Message value. |
| `Send(message)` | message | Delivery result or error. |

### Environment — Active, slot 10

Operating system and process environment information.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Architecture()` | None | See `GetArch()`. |
| `GetArch()` | None | Process architecture. |
| `GetEnv(name)` | variable name | Environment variable value, or an empty String when the variable is missing. |
| `GetHomeDir()` | None | User home directory. |
| `GetPlatform()` | None | Operating system name. |
| `GetScriptDir()` | None | Active script directory, or working directory if script path unset. |
| `GetTempDir()` | None | System temporary directory. |
| `HomeDir()` | None | See `GetHomeDir()`. |
| `NewLine()` | None | Platform newline sequence. |
| `OS()` | None | See `GetPlatform()`. |
| `ScriptDir()` | None | See `GetScriptDir()`. |
| `SetEnv(name, value)` | variable name and value | Sets process environment variable; returns `None` or error. |
| `TempDir()` | None | See `GetTempDir()`. |

### File — Active, slot 7

Synchronous whole-file text and byte operations. Errors should include the relevant path and operation.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `AppendText(path, content)` | path and String | Appends, creating file if needed; returns `None`. |
| `Copy(path, copyPath)` | source and destination paths | Copies file; returns `None`. |
| `Delete(path)` | path string | Deletes file; returns `None`. |
| `Exists(path)` | path string | Boolean; reports errors other than not-found. |
| `Length(path)` | path string | File size in bytes. |
| `Move(path, newPath)` | source and destination paths | Moves file; returns `None`. |
| `ReadBytes(path)` | path string | List of byte values `0..255`. |
| `ReadLines(path [, lineSeparator])` | path; optional separator, default `Environment.NewLine()` | List of lines with separators removed. |
| `ReadText(path)` | path string | Entire file as String. |
| `Remove(path)` | path string | See `Delete(path)`. |
| `Size(path)` | path string | See `Length(path)`. |
| `WriteBytes(path, byteValues)` | path and List of whole numbers `0..255` | Creates/replaces file; returns `None`. |
| `WriteText(path, content)` | path and String | Creates or replaces file; returns `None`. |

### Forms — Active

Cross-platform native desktop windows and controls via `github.com/gen2brain/iup-go` (slot 21). Controls are OS-native widgets (Win32, Cocoa, GTK3), not a custom-rendered canvas. Builds with `CGO_ENABLED=0` using `purego` and embedded prebuilt IUP libraries; Linux still requires GTK3 runtime libraries at launch.

Windows, controls, and menus are opaque `Handle` values (`ValHandle`). Handles are copied by value but compared by identity and must be destroyed explicitly with `Close`; destroying a window destroys its child controls. Multiple windows can be open at once; `Show` starts the UI loop only when it is not already running, and closing one window leaves the others alive. `ShowModal` runs a modal popup loop that disables other windows, keeps the modal above its owner, and returns when the modal is hidden or closed. All callbacks run on the UI thread inside the VM via a re-entrant frame, so PLAIN functions and closures work directly as event handlers. `iup.Open()` happens once per process; callbacks registered by an earlier REPL session are ignored after a new VM starts.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `AddButton(window, label, onClick)` | window handle, caption String, optional callback | Button `Handle`; `onClick` receives the button handle (if it takes an argument). |
| `AddCheckBox(window, label [, onChange])` | window, caption, optional callback | CheckBox `Handle`; callback receives `(handle, "YES"/"NO")`. |
| `AddDropdown(window, items [, onChange])` | window, List of Strings, optional callback | Dropdown `Handle`; first item selected by default; callback receives `(handle, valueString)`. |
| `AddGridBox(parent [, columns [, gap]])` | parent window/container, optional Numeric columns and Numeric gap | GridBox `Handle`; places children in aligned columns/rows (no cell spans). |
| `AddHBox(parent [, gap])` | parent window/container, optional Numeric gap | HBox `Handle`; places children left to right. |
| `AddLabel(window, text)` | window, String | Label `Handle` (word-wrapped). |
| `AddMultiLineTextBox(window [, initialText [, onChange]])` | window, optional String, optional callback | Multi-line TextBox `Handle` with scrollbars; callback receives `(handle, newText)`. |
| `AddRadioButton(window, label, group [, onChange])` | window, caption, group String, optional callback | RadioButton `Handle`; first button in a group is selected by default; callback receives `(handle, "YES"/"NO")`. |
| `AddTextBox(window [, initialText [, onChange]])` | window, optional String, optional callback | Single-line TextBox `Handle`; callback receives `(handle, newText)`. |
| `AddVBox(parent [, gap])` | parent window/container, optional Numeric gap | VBox `Handle`; places children top to bottom. |
| `Close(handle)` | any `Handle` | Hides the window first (so an active `ShowModal` exits), then destroys the handle and its descendants; returns `None`. |
| `CreateWindow(title [, width [, height]])` | title String, optional Numeric dimensions (default `480x320`) | Window `Handle`. |
| `Get(handle, property)` | `Handle`, property String | Property as String, Boolean, or Numeric (see below). |
| `Hide(window)` | window `Handle` | Hides the window without destroying it; ends an active `ShowModal`; returns `None`. |
| `InputBox(title, prompt [, initial [, maxLength]])` | Strings, optional initial String and Numeric length (default 256) | Struct `{Accepted: Boolean, Text: String}`. |
| `Message(title, text)` | Strings | Shows a native OK message box; returns `None`. |
| `MessageBox(title, text [, buttons [, icon]])` | Strings; buttons `OK`/`OKCancel`/`YesNo`/`YesNoCancel`, icon `Message`/`Error`/`Warning`/`Question`/`Info` | String response: `"OK"`, `"Cancel"`, `"Yes"`, or `"No"`. |
| `On(handle, event, callback)` | `Handle`, event String, Function/Closure | Registers an event handler; returns `None`. |
| `OpenFile([title [, filter]])` | optional title and filter Strings | Struct `{Accepted: Boolean, Path: String}`. |
| `Print([text])` | optional String | Opens the native print setup dialog; returns `None` (see limitations). |
| `SaveFile([defaultPath [, title [, filter]]])` | optional Strings | Struct `{Accepted: Boolean, Path: String}`. |
| `Set(handle, property, value)` | `Handle`, property String, String/Numeric/Boolean | Updates a property; returns `None`. |
| `SetItems(handle, items)` | Dropdown `Handle`, List of Strings | Replaces dropdown items and selects the first. |
| `SetMenu(window, menu)` | window `Handle`, nested List | Attaches a native menubar (see menu format below). |
| `Show(window)` | window `Handle` | Displays the window and starts the UI loop if it is not already running; returns when the loop exits (`Stop` or no visible windows remain). While the loop is active, showing another window returns immediately. |
| `ShowModal(window)` | window `Handle` | Displays the window modally and blocks until it is hidden (`Hide`), closed (`Close` or its `"Close"` event), or `Stop` is called. Other visible windows are disabled until it returns; nested modal calls are supported. |
| `Stop()` | none | Exits the UI loop cleanly; returns `None`. |

**Properties** (case-insensitive; accepted by `Set`/`Get`):
- `Text`, `Title`, `Caption`: caption of Label, Button, CheckBox, RadioButton, or Window; text of TextBox; 1-based selection index of Dropdown.
- `Value`: `VALUE` of TextBox, Dropdown, CheckBox, or RadioButton (Boolean-style `"YES"`/`"NO"` for toggles; use `Checked` instead).
- `Checked`, `Enabled`, `ReadOnly`, `Expand`, `Fill`: Boolean properties (`Set` accepts Boolean, Numeric, or `"Yes"`/`"No"`; `Get` returns Boolean). `Expand` makes a control or container fill the available space in its parent; `Fill` on HBox/VBox/GridBox stretches children along the box's main axis.
- `Selected`: 1-based Numeric selection index for Dropdown.
- `Gap`, `Columns`, `Rows`: Numeric layout properties for containers (also accepted on a Window, where they configure its root `Vbox`). `Columns`/`Rows` apply to GridBox.
- `Margin`, `Alignment`, `Size`: String properties; `Margin` is `"WxH"` padding, `Alignment` aligns children (`ALEFT`/`ACENTER`/`ARIGHT` for VBox, `ATOP`/`ACENTER`/`ABOTTOM` for HBox; GridBox also accepts `"col:lin"` such as `"ALEFT:ACENTER"`), `Size` is `"WxH"` for a Window (a minimum/natural size; the native layout may grow it).
- Uppercase backend attribute names (e.g. `"MARGIN"`, `"SIZE"` on a TextBox, `"1"`) are accepted as an escape hatch and take precedence over normalized property names.

**Layout** — windows hold a root `Vbox`; `AddHBox`, `AddVBox`, and `AddGridBox` create nested container `Handle`s that accept the same child controls and containers as a window. Radio groups are scoped to their parent container, so separate forms or boxes can reuse the same group name:

```plain
Var row As Handle = Forms.AddHBox(win, 8)
Forms.AddLabel(row, "Name:")
Var nameBox As Handle = Forms.AddTextBox(row, "Ada")
Forms.Set(nameBox, "Expand", True)
```

`GridBox` aligns children by column (`AddGridBox(win, 2, 6)` creates a 2-column form grid) but does not support cell spans or weighted columns.

**Window lifecycle** — call `Show` on the main window once; additional modeless windows can be created and shown from callbacks while the loop is running. Call `ShowModal` to open a blocking child window; hide it with `Hide` (or close it with `Close`) from a callback, and call `Close` on its handle after `ShowModal` returns to free it. A `"Close"` handler returning `False` vetoes the close:

```plain
Var modalDialog As Handle

Function OnModalClose(w As Handle) As Boolean
    Return False   ' veto the window's X button until the user is done
End Function

Function OnHideModal(b As Handle)
    Forms.Hide(modalDialog)
End Function

Function OnOpenModal()
    modalDialog = Forms.CreateWindow("Settings", 300, 160)
    Var okBtn As Handle = Forms.AddButton(modalDialog, "Done", OnHideModal)
    Forms.On(modalDialog, "Close", OnModalClose)
    Forms.ShowModal(modalDialog)
    Forms.Close(modalDialog)
End Function
```

`Forms.Stop()` exits the UI loop from any callback or goroutine. Allowing the last visible window's `"Close"` event also ends the loop. See `examples/forms.plain` for modal and modeless windows together, and `examples/notes.plain` for a complete notebook app with menus, native file/message dialogs, modal prompts, live modeless statistics, and JSON persistence.

**Events** for `On` (callback arguments are trimmed to the callback's parameter count, so zero-argument handlers are valid):
- `"Click"` / `"ACTION"`: `(handle, value)` where `value` is the text/state for toggles, dropdowns, and text boxes.
- `"Change"` / `"VALUECHANGED"`: `(handle, value)`.
- `"Close"` / `"CLOSE"`: `(window)`; returning `False` (or raising an error) vetoes the close. Otherwise a modeless window is hidden while other windows stay alive, and a modal `ShowModal` returns.
- `"PostMessage"` / `"POSTMESSAGE"`: `(handle, payload)`; delivers a message sent to the UI thread from another goroutine.

**Menu format** — nested Lists, where each entry is `[title, childrenOrAction]` (or `["-"]` for a separator). A List in the second position creates a submenu; a Function/Closure creates a clickable item:

```plain
Forms.SetMenu(win, [
    ["File", [["Open...", OnOpen], ["-"], ["Exit", Forms.Stop]]],
    ["Help", [["About", OnAbout]]]
])
```

**Limitations:** `Print` opens the native print dialog but does not send `text` to a printer yet; `GridBox` has no cell spans or weighted columns; GTK3 runtime libraries are required on Linux; callbacks from an expired REPL session are ignored; all widget attribute calls and `ShowModal` must run on the UI thread (the CLI does this by default; use `"PostMessage"` to deliver work from other goroutines). See `examples/forms.plain` and `examples/notes.plain` for complete programs.

### Image — Planned

Load, save, resize, crop, and inspect raster images.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Crop(image, x, y, width, height)` | source rectangle | Cropped image. |
| `GetPixel(image, x, y)` | image and coordinate | Color value. |
| `Load(path)` | image path | Image handle. |
| `Open(path)` | image path | See `Load(path)`. |
| `Resize(image, width, height)` | image and positive dimensions | Resized image value/handle. |
| `Save(image, path)` | image handle and destination path | Saves image. |
| `SetPixel(image, x, y, color)` | image, coordinate, color | Updated image or mutation; choose one model consistently. |

### Input — Planned

Hardware state polling for games and interactive programs. Define key/button constants and polling cadence.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `GetJoystickAxis(joyId, axisId)` | device and axis identifiers | Numeric axis value with documented range. |
| `GetMouseX()` | None | Pointer x coordinate. |
| `GetMouseY()` | None | Pointer y coordinate. |
| `IsKeyDown(keyCode)` | key code | Boolean current state. |
| `IsMouseButtonDown(buttonCode)` | button code | Boolean current state. |
| `KeyDown(...)` | key code | See `IsKeyDown(keyCode)`. |
| `MouseButtonDown(...)` | button code | See `IsMouseButtonDown(buttonCode)`. |
| `MouseX()` | None | See `GetMouseX()`. |
| `MouseY()` | None | See `GetMouseY()`. |

### JSON — Active, slot 13

JSON parsing, serialization, and path access.

JSON objects map to `Struct`, arrays map to `List`, strings map to `String`, booleans map to `Boolean`, numbers map to `Numeric`, and `null` maps to `None`. Because PLAIN currently represents `Numeric` values as IEEE 754 `float64`, JSON integers outside exact `float64` range are not guaranteed to round-trip exactly. Stringify rejects non-finite Numeric values and unsupported PLAIN values.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Decode(text)` | JSON text | See `Parse(text)`. |
| `Encode(...)` | serializable PLAIN value and options | See `Stringify(value [, options])`. |
| `GetPath(value, pathExpression)` | value and path expression | Nested value or `None`. Supports dot keys and bracket access, such as `$.users[0].name`, `[0]`, and `["key"]`. |
| `Parse(text)` | JSON text | PLAIN value; malformed input raises a useful error. |
| `Stringify(value [, options])` | serializable PLAIN value and options | JSON text. |

### List — Active, slot 2

Immutable operations on ordered Lists. Items are indexed from `1` through `List.Len(list)`.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Append(list, value)` | List and value | Copy with value appended. |
| `Clone(list)` | List | Deep value copy. |
| `Concat(list1, list2)` | Two Lists | New List containing both in order. |
| `Contains(list, value)` | List and value | Boolean indicating whether value occurs using PLAIN equality semantics. |
| `Count(list)` | List | See `Len(list)`. |
| `Delete(list, index)` | List; valid 1-based whole-number index | Copy with indexed item removed. |
| `Empty()` | None | Empty List. |
| `Find(list, value)` | List and supported scalar value | 1-based index of first match, or `0` if absent. Currently intended for Numeric and String elements. |
| `First(list [, default])` | List; optional fallback | First item; fallback or `None` when empty. |
| `Last(list [, default])` | List; optional fallback | Last item; fallback or `None` when empty. |
| `Len(list)` | List | Number of items. |
| `Reverse(list)` | List | Reversed copy. |
| `Skip(list, n)` | List and non-negative count | Copy after skipping up to the first `n` items. |
| `Slice(list, start [, length])` | List, 1-based start, optional length | Copy of requested range. Boundary behavior to be specified consistently. |
| `Sort(list)` | List of comparable scalar values | Sorted ascending copy. |
| `SortAsc(list)` | List of comparable scalar values | See `Sort(list)`. |
| `SortBy(list, fieldName [, direction])` | List of Structs, field name, optional `"Asc"`/`"Desc"` | Copy sorted by named field. |
| `SortDesc(list)` | List of comparable scalar values | Sorted descending copy. |
| `Take(list, n)` | List and non-negative count | Copy containing up to the first `n` items. |
| `Update(list, index, value)` | List, valid 1-based index, replacement | Copy with indexed item replaced. |

### Locale — Active, slot 20

Locale discovery and explicit locale-aware formatting. Locale identifiers are BCP 47 tags; formatting never changes process-global locale settings. `Current` reads `LC_ALL`, `LC_MESSAGES`, then `LANG`, skips `C`/`POSIX`, and falls back to `en-US`. Number formatting accepts Map options `MinimumFractionDigits` and `MaximumFractionDigits` (whole numbers from 0 to 15) and `UseGrouping` (Boolean); defaults are 0, 3, and true. Currency codes are optional ISO 4217 codes, defaulting to the currency inferred from the locale. Dates use Unix-millisecond timestamps, default to the `Medium` style and UTC, and accept Map options `Style` (`Short`, `Medium`, `Long`, `Full`, `DateTime`, or `Time`) and `TimeZone` (IANA zone name). Date styles are available for the supported region-specific locales; unsupported locales and invalid options raise errors.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Current()` | None | See `GetSystemLocale()`. |
| `FormatCurrency(amount, localeCode [, currencyCode])` | Numeric amount, BCP 47 locale, optional ISO 4217 currency code | Localized currency string. |
| `FormatDate(timestamp, localeCode [, options])` | Unix-millisecond timestamp, BCP 47 locale, optional Map options | Localized date/time string. |
| `FormatNumber(number, localeCode [, options])` | Numeric value, BCP 47 locale, optional Map options | Localized number string. |
| `GetSystemLocale()` | None | Detected locale identifier or `en-US` fallback. |

### Log — Active, slot 19

Structured application logging emits one JSON Lines record per event. Records contain an RFC3339Nano UTC `timestamp`, lowercase `level`, `message`, and a `fields` object. Fields accept a Struct or a Map with String keys and JSON-serializable values. The default threshold is Info; levels are case-insensitive `Debug`, `Info`, `Warn`, and `Error`. Output defaults to stderr. `SetOutputFile` appends to or creates the selected file; an empty path restores stderr. All functions return None.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Debug(message [, fields])` | String message and optional Struct or Map | Emits debug event when level permits. |
| `Error(message [, fields])` | String message and optional Struct or Map | Emits error event. |
| `Info(message [, fields])` | String message and optional Struct or Map | Emits informational event. |
| `SetLevel(level)` | String severity threshold | Sets minimum emitted level. |
| `SetOutputFile(path)` | String destination path | Appends log output to file; empty path restores stderr. |
| `Warn(message [, fields])` | String message and optional Struct or Map | Emits warning event. |
| `Warning(message [, fields])` | Same as `Warn(...)` | Alias for `Warn(...)`. |

### Map — Active, slot 11

Immutable key-value collections. Supported keys are String, Numeric, and Boolean; composite keys are rejected. Entry order is insertion order.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `ContainsKey(...)` | Map and supported key | See `Has(map, key)`. |
| `Count(map)` | Map | See `Len(map)`. |
| `Delete(...)` | Map and key | See `Remove(map, key)`. |
| `Empty()` | None | Empty Map. |
| `Entries(map)` | Map | List of Structs with `Key` and `Value`, in insertion order. |
| `Get(map, key)` | Map and key | Value, or `None` if missing. |
| `GetOr(map, key, defaultValue)` | Map, key, fallback | Value or fallback. |
| `Has(map, key)` | Map and supported key | Boolean indicating key presence. |
| `Keys(map)` | Map | List of keys in insertion order. |
| `Len(map)` | Map | Number of entries. |
| `Remove(map, key)` | Map and key | New Map without key. |
| `Set(map, key, value)` | Map, key, value | New Map with key set. |
| `Values(map)` | Map | List of values in insertion order. |


### Math — Active, slot 5

Common Numeric operations. Trigonometric functions use radians. List-statistics functions accept a List of Numeric values. Empty-list and non-finite-value policies should be defined uniformly before implementation.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Abs(n)` | Numeric | Absolute value. |
| `ACos(n)` | Numeric | Inverse cosine in radians; domain errors as appropriate. |
| `Annuity(rate, periods)` | decimal rate and period count | Annuity factor/result; specify payment timing and zero-rate behavior. |
| `ASin(n)` | Numeric | Inverse sine in radians; domain errors as appropriate. |
| `ATan(n)` | Numeric | Inverse tangent in radians. |
| `Average(numbers)` | List of Numeric | See `Mean(numbers)`. |
| `Ceil(n)` | Numeric | Smallest integer greater than or equal to `n`. |
| `Cos(n)` | Angle in radians | Cosine. |
| `Deg(radians)` | Radians | Degrees. |
| `E()` | None | Euler's number. |
| `Floor(n)` | Numeric | Largest integer less than or equal to `n`. |
| `HCos(n)` | Numeric | Hyperbolic cosine. |
| `HSin(n)` | Numeric | Hyperbolic sine. |
| `HTan(n)` | Numeric | Hyperbolic tangent. |
| `Ln(n)` | Positive Numeric | See `LogN(n)`. |
| `Log(n)` | Positive Numeric | Base-10 logarithm. |
| `LogN(n)` | Positive Numeric | Natural logarithm. |
| `Max(numbers)` | List of Numeric | Maximum value. |
| `Mean(numbers)` | List of Numeric | Arithmetic mean. |
| `Median(numbers)` | List of Numeric | Median; for even count, arithmetic mean of the middle pair. |
| `Min(numbers)` | List of Numeric | Minimum value. |
| `Mod(a, b)` | Numeric operands | Modulo result using a documented sign convention. |
| `Mode(numbers)` | List of Numeric | Most frequent value; tie and no-repeated-value behavior to be specified. |
| `Pi()` | None | Pi constant (document actual precision contract). |
| `Pow(base, exponent)` | Numeric base and exponent | Base raised to exponent. |
| `Power(...)` | Numeric base and exponent | See `Pow(base, exponent)`. |
| `PVal(rate, cashFlows)` | decimal rate and List of Numeric cash flows | Present value of cash flows; first flow timing to be specified. |
| `Rad(degrees)` | Degrees | Radians. |
| `Range(numbers)` | List of Numeric | Maximum minus minimum. |
| `Rem(a, b)` | Numeric operands | Remainder operation; distinguish sign behavior from `Mod`. |
| `Round(n [, decimals])` | Numeric; optional decimal places | Rounded Numeric; default places and tie-breaking policy to match `Decimal.Round`. |
| `Sign(n)` | Numeric | `-1`, `0`, or `1`. |
| `Sin(n)` | Angle in radians | Sine. |
| `Sqrt(n)` | Numeric | Square root; negative input error policy to be specified. |
| `SquareRoot(n)` | Numeric | See `Sqrt(n)`. |
| `StandardDeviation(numbers)` | List of Numeric | See `StdDev(numbers)`. |
| `StdDev(numbers)` | List of Numeric | Square root of variance, under the same population/sample convention. |
| `Sum(numbers)` | List of Numeric | Sum. |
| `Tan(n)` | Angle in radians | Tangent. |
| `ToDegrees(...)` | Radians | See `Deg(radians)`. |
| `ToRadians(...)` | Degrees | See `Rad(degrees)`. |
| `Var(numbers)` | List of Numeric | Variance; population versus sample definition must be chosen and documented. |
| `Variance(numbers)` | List of Numeric | See `Var(numbers)`. |

### Network — Active, slot 16

HTTP client for API and web requests. Each call creates an independent request from explicit options; there is no mutable global header state.

Responses are Structs containing `Status` (Numeric), `StatusText` (String reason phrase), `Headers` (Map from canonical header names to Lists of String values), `Body` (String), and `URL` (final URL after redirects). Non-2xx statuses are responses, not errors. Options are Maps: `Headers` maps String names to String values; `Body` is a String; `Timeout` is a whole number of milliseconds from 1 through 600000 (default 30000); `FollowRedirects` is Boolean (default true, subject to the standard 10-redirect limit); `TLSVerify` is Boolean (default true; false disables certificate verification and should only be used deliberately); `Query` maps String keys to scalar String, Numeric, Boolean, or None values, or Lists of those values. Existing URL query parameters are preserved and option values appended. Only `http` and `https` URLs are accepted. `Post` and `Put` take their body positionally; do not also pass the `Body` option to those helpers.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Delete(url [, options])` | URL and options | DELETE response. |
| `Get(url [, options])` | URL and options | GET response. |
| `Post(url, body [, options])` | URL, String body, options | POST response. |
| `Put(url, body [, options])` | URL, String body, options | PUT response. |
| `Request(method, url [, options])` | HTTP method, URL, options | Response Struct. |

### PDF — Planned

Create and inspect portable documents. Decide whether the first release is generation-only.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `AddPage(document [, pageSize])` | document and optional format | Adds page. |
| `AddText(document, text, x, y [, options])` | document, text, coordinates, options | Adds positioned text. |
| `Create(path [, pageSize])` | destination and optional page format | Document handle. |
| `ReadText(path)` *(optional future)* | PDF path | Extracted text as String or page List. |
| `Save(document)` | document handle | Writes document to configured path. |

### Random — Active, slot 6

Pseudorandom values and selection. `Seed` resets the shared generator; deterministic sequences are useful for repeatable scripts, not cryptographic security.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Chance(percentage)` | Numeric from `0` to `100` | Boolean with the supplied probability. |
| `Choice(list)` | List | Random element, or `None` for empty List. |
| `Float()` | None | Numeric in `[0, 1)`. |
| `Guid()` | None | Random hexadecimal GUID string with separators. UUID version/variant contract to be stated. |
| `Int(min, max)` | Numeric whole-number inclusive bounds | Random integer in inclusive range; reversed bounds are accepted. |
| `Seed(number)` | finite signed 64-bit integer | Resets shared generator; returns `None`. |
| `Shuffle(list)` | List | Shuffled copy. |
| `UUID()` | None | See `Guid()`. |

### Sound — Planned

Playback of sound effects and basic background tracks.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `LoadSound(path)` | audio path | Sound handle. |
| `Open(path)` | audio path | See `LoadSound(path)`. |
| `Play(sound)` | sound handle | See `PlaySound(sound)`. |
| `PlaySound(sound)` | sound handle | Starts playback. |
| `SetVolume(sound, level)` | sound handle and documented level range | Sets playback volume. |
| `Stop(sound)` | sound handle | See `StopSound(sound)`. |
| `StopSound(sound)` | sound handle | Stops playback. |

### String — Active, slot 3

Unicode-aware text operations. Position arguments are 1-based code-point positions. Number formatting details should be shared with `Decimal` where applicable.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Bin(number)` | number | Binary representation string. |
| `Chr(code)` | valid Unicode code point | One-code-point string. |
| `Code(text)` | exactly one-code-point string | Numeric Unicode code point. |
| `Escape(text)` | text | JSON-escaped String including surrounding double quotes. |
| `FromNumeric(number)` | Numeric value | Decimal representation. |
| `Hex(number)` | number | Hexadecimal representation string. |
| `IndexOf(...)` | text, search text, optional 1-based start | See `InStr(text, find [, start])`. |
| `InStr(text, find [, start])` | text, search text, optional 1-based start | 1-based match position; `0` if not found. |
| `IsNumeric(text)` | text | True if trimmed input parses as finite Numeric. |
| `Join(list, delimiter)` | List and delimiter | String joining string representations of items. |
| `LCase(text)` | text | See `Lower(text)`. |
| `Left(text, count)` | text and non-negative count | Up to `count` code points from the left. |
| `Len(text)` | text | Unicode code-point count. |
| `Length(text)` | text | See `Len(text)`. |
| `Lower(text)` | text | Lowercase text. |
| `LTrim(text)` | text | See `TrimLeft(text)`. |
| `Mid(text, start [, length])` | text, 1-based start, optional non-negative length | Substring beginning at `start`. |
| `Oct(number)` | number | Octal representation string. |
| `Pad(text, length)` | text and target code-point length | Centers with whitespace; extra pad goes to the right. Unchanged if already long enough. |
| `PadLeft(text, length)` | text and target length | Adds leading whitespace to target length. |
| `PadRight(text, length)` | text and target length | Adds trailing whitespace to target length. |
| `ParseNumeric(text)` | text | Parsed Numeric; runtime error if invalid. |
| `Quote(text [, quoteChar [, quoteChar2]])` | text; optional opening and closing delimiter | Wraps text; default delimiter is `"`. Does not imply escaping. |
| `Repeat(text, count)` | text and non-negative whole count | Repeated string. |
| `Replace(text, target, replacement)` | text and two strings | Text with all occurrences replaced. |
| `Reverse(text)` | text | Reversed code-point sequence. |
| `Right(text, count)` | text and non-negative count | Up to `count` code points from the right. |
| `RTrim(text)` | text | See `TrimRight(text)`. |
| `Split(text, delimiter)` | text and delimiter | List of substrings. Empty-delimiter behavior to be specified. |
| `Str(number)` | Numeric value | See `FromNumeric(number)`. |
| `ToNumber(text)` | text | See `ParseNumeric(text)`. |
| `ToNumeric(text)` | text | Numeric or `0` if invalid; compatibility function. Prefer explicit parse functions. |
| `Trim(text)` | text | Removes leading and trailing whitespace. |
| `TrimLeft(text)` | text | Removes leading whitespace. |
| `TrimRight(text)` | text | Removes trailing whitespace. |
| `TryToNumeric(text)` | text | Struct `{Ok As Boolean, Value As Numeric}`; invalid input has `Ok = False`. |
| `UCase(text)` | text | See `Upper(text)`. |
| `Upper(text)` | text | Uppercase text. |

### Struct — Active, slot 4

Reflection and conversion for Struct values. Struct field order is not guaranteed unless explicitly stated.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Clone(structValue)` | Struct | Deep value copy. |
| `ContainsKey(...)` | Struct and string key | See `HasKey(structValue, keyName)`. |
| `HasKey(structValue, keyName)` | Struct and string key | Boolean indicating whether field exists. |
| `Keys(structValue)` | Struct | List of field names in lexicographic order. |
| `ToMap(structValue)` | Struct | Map containing its fields and values. |

### System — Active, slot 0

Process control and runtime error interception.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Exec(command, args...)` *(Proposed)* | command and zero or more string arguments | Process result; exact result shape and security policy to be specified. |
| `Exit(code)` | `code`: numeric process status | Stops script execution; CLI runner exits with this status. Not passed to the runtime error handler. |
| `GetPID()` *(Proposed)* | None | Current process identifier as Numeric. |
| `SetErrorHandler(handlerFn)` | `handlerFn`: function or closure | Registers the global callback for VM runtime faults. |
| `Sleep(milliseconds)` *(Proposed)* | non-negative duration | Suspends execution. See `Time.Sleep`. |
| `Spawn(command, args...)` *(Proposed)* | command and arguments | Process handle or identifier; lifecycle API to be specified. |

### Testing — Active, slot 14

Small script-friendly assertion helpers. A test runner and reporting format may be layered on later.

`Assert`, `Equal`, and `NotEqual` report labeled failures through the existing runtime error mechanism. `Throws` executes a PLAIN zero-argument Function or closure and verifies whether it raises a runtime error. Composite values use the existing deep PLAIN equality behavior. The runner/reporting layer belongs outside the module initially, so `examples/auto/*.plain` remain directly runnable.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Assert(condition [, message])` | Boolean and optional message | Raises test failure if false. |
| `Equal(expected, actual [, message])` | values and optional message | Passes under PLAIN equality or reports mismatch. |
| `NotEqual(expected, actual [, message])` | values and optional message | Passes when unequal. |
| `Throws(action [, message])` | callback and optional message | Passes if callback raises runtime error. |

### Time — Active, slot 8

Unix-millisecond timestamps and delays. Timestamps are Numeric milliseconds since Unix epoch.

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Delay(...)` | non-negative duration | See `Sleep(milliseconds)`. |
| `Format(timestamp)` | Unix-millisecond timestamp | `YYYY-MM-DD HH:MM:SS` text; timezone is host local time unless specified. |
| `FormatDateTime(...)` | Unix-millisecond timestamp | See `Format(timestamp)`. |
| `Now()` | None | Current Unix timestamp in milliseconds. |
| `Sleep(milliseconds)` | non-negative duration | Suspends execution; returns `None`. |
| `Timestamp()` | None | See `Now()`. |

### XML — Active, slot 17

`Parse`/`Decode` return an opaque `XMLNode` document handle. Parsing is strict, requires one root element, limits element nesting to 1024 levels, and never resolves external entities; all DTD/directive declarations are rejected, while the five predefined XML entities are supported. Namespace declarations are parsed and retained. Query expressions are a deliberately small XPath-like subset: child `/`, descendant `//`, element names, `*`, `text()`, `@attribute`, 1-based numeric predicates, and attribute-equality predicates. Unprefixed names match local names across namespaces; `Q{URI}local` performs an exact namespace match. Prefix-based XPath namespace bindings and other XPath features are not supported. A single result is returned as an `XMLNode` or String, multiple results as a List, and no results as None. Serialization normalizes XML formatting and namespace prefixes.

`Serialize`/`ToString` accept an optional Map with `Pretty` (Boolean, default false) and `Indent` (String, default two spaces).

| Function | Parameters | Returns / behavior |
|---|---|---|
| `Decode(text)` | XML text | See `Parse(text)`. |
| `Parse(text)` | XML text | XMLNode document; malformed input and DTD/directives raise errors. |
| `Query(node, expression)` | XMLNode and supported path expression | Single XMLNode/String, List of results, or None. |
| `Select(node, expression)` | XMLNode and supported path expression | See `Query(node, expression)`. |
| `Serialize(node [, options])` | XMLNode and optional formatting Map | See `ToString(node [, options])`. |
| `ToString(node [, options])` | XMLNode and optional formatting Map | XML text. |

## Cross-module design decisions to settle

### Recommended implementation sequence

1. **Testing — active**: Assertion helpers reuse PLAIN runtime error handling and deep value equality; `examples/auto/testing.plain` exercises them. A separate test runner/reporting layer can follow later.
2. **Database — active**: CGo-free SQLite provides `:memory:` and file-backed connections, WAL for files, bound parameters, row Structs, and explicit transactions.
3. **Network — active**: Request-scoped headers, query, body, timeout, redirect, and TLS options with one consistent response Struct.
4. **XML — active**: Strict parsing without DTDs or entity resolution, a documented XPath-like query subset, and normalized serialization.
5. **Debugging, Log, and Locale — active**: Runtime diagnostics, structured application logging, and explicit-locale presentation are available.
6. **Forms — active**: Native GUI widgets, composable HBox/VBox/GridBox layout, and modal/multi-window lifecycle via `iup-go` behind a backend-neutral adapter with a re-entrant VM callback executor. See `examples/forms.plain` and `examples/notes.plain`.
7. **Image, Sound, PDF, Canvas, and Input**: Defer until the process, callback, handle, and rendering/layout models are settled. These can be split into generation-only or lightweight subsets where useful.

Keep Email as a candidate until credential and delivery policy are specified; keep Email and Security-sensitive capabilities behind explicit configuration.

1. Specify `None`, empty List, missing Map key, and parse-failure behavior consistently.
2. Define numeric edge cases for empty statistical Lists, division by zero, NaN/infinity, and integer conversion.
3. Keep aliases stable and equivalent to their canonical functions. Add aliases when they improve readability or preserve familiar BASIC vocabulary.
4. Define whether external resources (database, image, window, sound, process, stream) are mutable handles or immutable values, and provide explicit close/dispose operations where needed.
5. Standardize option Structs for extensible APIs such as CSV, HTTP, locale formatting, and PDF.
6. Add runnable examples after each library contract stabilizes, and keep them aligned with the runtime's actual syntax.
