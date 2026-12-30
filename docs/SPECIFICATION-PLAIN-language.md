# PLAIN Language Specification (v0.1)

**PLAIN** (Programming Language Allowing Implementation Neatly) is an approachable, modern BASIC-inspired programming language built for fast, simple desktop applications and general-purpose tools.

This document serves as the official specification for the language syntax, type system, execution model, and core standard library design.

---

## 1. Core Principles

1. **One Obvious Way:** Reduce redundant language constructs. Prefer clean, unified abstractions over syntactic sugar.
2. **Predictable Semantics:** Pass-by-value semantics by default. No raw pointers, manual pointer arithmetic, or explicit reference parameters (`ByRef`).
3. **Batteries Included:** Rich standard library covering native GUI bindings, networking, persistent storage (SQLite), and standard data formats (JSON, CSV).
4. **Sandboxed Interoperability:** External system integration occurs via standard interfaces (OS signals, standard IO streams, network APIs, local files) rather than unsafe raw foreign function interface (FFI) memory access.

---

## 2. Type System

PLAIN features a small, opinionated set of primitive and composite types:

| Type Name | Description | Built-in Representation |
| :--- | :--- | :--- |
| `String` | UTF-8 encoded sequence of text characters | Native UTF-8 string |
| `Numeric` | Unified number type for integer and floating-point math | IEEE 754 64-bit float (`float64`) |
| `Boolean` | Truth value (`True` or `False`) | 1-bit boolean |
| `None` | Represents the absence of a value | Unit / None singleton |
| `List` | Dynamic, ordered sequence of elements with 1-based indexing | Dynamic array |
| `Map` | Immutable key-value collection with insertion order | Ordered map |
| `Struct` | Heterogeneous key-value record and data container | Map / Named record |
| `Function` | First-class executable blocks, closures, and native builtins | Function / Closure pointer |
| `Database`, `Transaction`, `XMLNode`, `Handle` | Opaque handles returned by the Database, XML, and Forms modules | Native resource/window/control handles |

### 2.1 Mutability and Declarations
Variables are explicitly bound using `Var` (mutable) or `Const` (immutable). Assigning
to a `Const` binding is a compile-time error. `Const` declarations require an initializer.
A typed `Var` may omit its initializer; primitive variables receive their zero value, lists
start empty, maps start empty, and declared `Struct` variables receive a fresh record whose
fields have their type's default values. A field that would recursively contain its enclosing
record defaults to `None`.

`Const` enforces binding immutability and rejects direct property assignment through a
`Const` binding, including nested property paths rooted at a `Const` identifier
(e.g. `e.Count = 1` or `o.Inner.X = 1`). PLAIN also uses value-copy semantics for
composite values passed across assignments, calls, returns, and container updates to
reduce aliasing surprises.

```plain
Const AppName As String = "PLAIN Desktop"
Var UserCount As Numeric = 42
Var currentRoom As Room
```

### 2.2 Polymorphic Operators
- **`+` (Addition / Concatenation):** Performs arithmetic addition when both operands are `Numeric`, and string concatenation when both operands are `String`.

---

## 3. Syntax Overview

### 3.1 Identifiers, Keywords, and Comments
- Keywords are case-insensitive (e.g., `Function`, `function`, and `FUNCTION` are equivalent), though **PascalCase** is idiomatic.
- Statements are line-delimited (newline character). A trailing backslash (`\`) joins the next physical line to the current logical line. Multiple statements per logical line are not permitted.
- **Comments:** Single-quote characters (`'`) denote single-line comments extending to the end of the line.
- **Strings:** Double-quoted strings end at the next double quote; backslashes have no escape semantics. Use `String.Chr(34)` to construct an embedded quote.

### 3.2 Functions
Functions are the sole executable block unit (there are no separate `Sub` or `Procedure` keywords). 
- If a function has no explicit return statement, or returns without an expression, it returns `None`.

```plain
Function Add(a As Numeric, b As Numeric) As Numeric
    Return a + b
End Function

Function Greet(name As String)
    Console.Print("Hello, " + name)
    ' Implicitly returns None
End Function
```

### 3.3 Method Binding on Structs
Functions can be bound to a target `Struct` as receiver methods (similar to Go):

```plain
Struct Vector2D
    X As Numeric
    Y As Numeric
End Struct

Function (v As Vector2D) Multiply(factor As Numeric)
    v.X = v.X * factor
    v.Y = v.Y * factor
End Function
```

`Struct` declarations define data records, not classes. A record can be created as a
typed variable and populated through its fields; ordinary functions may return records
or collections of records without requiring constructors or object identity.

### 3.4 Control Flow

#### If Statements
```plain
If count > 10 Then
    Console.Print("High")
ElseIf count > 5 Then
    Console.Print("Medium")
Else
    Console.Print("Low")
End If
```

Conditions support `And` and `Or` (`And` binds more tightly than `Or`). A single
`=` is also accepted as equality inside an `If` or `ElseIf` condition; `==`
continues to work. Outside conditions, `=` remains the assignment operator.

#### For Loops (Unified)
PLAIN features a single `For` construct covering numeric ranges and collection iteration:

```plain
' Range Loop
For i As Numeric = 1 To 10 Step 1
    Console.Print(i)
End For

' List Iteration (value, or index and value)
Var items As List = ["Apple", "Banana", "Cherry"]
For item In items
    Console.Print(item)
End For
For i, item In items
    Console.Print(i)    ' 1-based index
    Console.Print(item)
End For

' Map Iteration (key and value)
Var counts As Map = Map.Empty()
counts = Map.Set(counts, "a", 1)
For key, value In counts
    Console.Print(key)
End For
```

#### While Loops
Use `While` when the number of iterations depends on a condition evaluated at
the start of each iteration:

```plain
Var count As Numeric = 0
While count < 10
    count = count + 1
    If count == 5 Then
        Break
    End If
End While
```

`Break` immediately exits the innermost active `For` or `While` loop. `Continue`
skips to the next iteration of the innermost active `For` or `While` loop. Using
`Break` or `Continue` outside a loop is a compile-time error.

#### Select Case Statements
Multi-branch condition matching uses structured `Select Case` blocks:

```plain
Select Case status
    Case "Pending"
        HandlePending()
    Case "Active", "Running"
        Execute()
    Case Else
        HandleUnknown()
End Select
```

---

## 4. Grammar Specification (EBNF)

Below is the formal Extended Backus-Naur Form (EBNF) grammar defining PLAIN syntax.

```ebnf
Program          = { Statement | FunctionDecl | StructDecl | Comment } ;

Comment          = "'" { any_char_except_newline } ;

Statement        = VarDecl
                 | Assignment
                 | IfStmt
                 | ForStmt
                 | WhileStmt
                 | BreakStmt
                 | ContinueStmt
                 | SelectStmt
                 | ReturnStmt
                 | ExpressionStmt ;

(* Declarations *)
VarDecl          = ( "Var" | "Const" ) Identifier [ "As" TypeName ] [ "=" Expression ] ;
StructDecl       = "Struct" Identifier { MemberDecl } "End" "Struct" ;
MemberDecl       = Identifier "As" TypeName ;

FunctionDecl     = "Function" [ MethodReceiver ] Identifier "(" [ ParameterList ] ")" [ "As" TypeName ] 
                   { Statement } 
                   "End" "Function" ;

MethodReceiver   = "(" Identifier "As" TypeName ")" ;
ParameterList    = Parameter { "," Parameter } ;
Parameter        = Identifier "As" TypeName ;

(* Control Flow *)
IfStmt           = "If" Condition "Then" { Statement }
                   { "ElseIf" Condition "Then" { Statement } }
                   [ "Else" { Statement } ]
                   "End" "If" ;
Condition        = Expression | Expression "=" Expression ;

ForStmt          = "For" ( RangeLoop | IterLoop ) { Statement } "End" "For" ;
RangeLoop        = Identifier "As" "Numeric" "=" Expression "To" Expression [ "Step" Expression ] ;
IterLoop         = Identifier [ "," Identifier ] "In" Expression ;
WhileStmt        = "While" Expression { Statement } "End" "While" ;
BreakStmt        = "Break" ;
ContinueStmt     = "Continue" ;

SelectStmt       = "Select" "Case" Expression 
                   { CaseClause } 
                   [ "Case" "Else" { Statement } ] 
                   "End" "Select" ;
CaseClause       = "Case" ExpressionList { Statement } ;

ReturnStmt       = "Return" [ Expression ] ;
ExpressionStmt   = Expression ;

(* Types & Expressions *)
TypeName         = "String" | "Numeric" | "Boolean" | "List" | "Map" | "Struct" | "Function"
                 | "Database" | "Transaction" | "XMLNode" | "Handle" | Identifier ;
ExpressionList   = Expression { "," Expression } ;
Expression       = LogicalOr ;
LogicalOr        = LogicalAnd { "Or" LogicalAnd } ;
LogicalAnd       = Equality { "And" Equality } ;
Equality         = Relational { ( "==" | "!=" ) Relational } ;
Relational       = Additive { ( "<" | "<=" | ">" | ">=" ) Additive } ;
Additive         = Multiplicative { ( "+" | "-" ) Multiplicative } ;
Multiplicative   = Unary { ( "*" | "/" ) Unary } ;
Unary            = [ "-" ] Primary ;
Primary          = Literal 
                 | Identifier 
                 | CallOrAccess 
                 | "(" Expression ")" ;

CallOrAccess     = Primary ( "(" [ ExpressionList ] ")" | "." Identifier | "[" Expression "]" ) ;

Literal          = NumericLiteral | StringLiteral | BooleanLiteral | ListLiteral | "None" ;
NumericLiteral   = digit { digit } [ "." digit { digit } ] ;
StringLiteral    = '"' { any_character_except_double_quote } '"' ;
BooleanLiteral   = "True" | "False" ;
ListLiteral      = "[" [ ListElements ] "]" ;
ListElements     = Expression { "," Expression } [ "," ] ;

Identifier       = letter { letter | digit | "_" } ;
```

Within `If` and `ElseIf` conditions, `=` may be used in place of `==` for
equality. `And` has higher precedence than `Or`. String literals do not process
escape sequences, and may contain newlines before their closing quote.

---

## 5. Execution Model & Interactive Tooling

1. **Compilation Strategy:** Source code is parsed into an Abstract Syntax Tree (AST) and compiled into compact PLAIN Bytecode (`.pbc`). Top-level functions are initialized before executable top-level statements, so functions can be called before their declarations.
2. **Virtual Machine (VM):** The bytecode is executed by a lightweight stack-based VM written in Go. Standard library modules are pre-seeded into global slots as native struct namespaces. The 21 registered modules occupy slots `0` through `20`; slots `21` through `29` are reserved, and user globals begin at slot `30`.
3. **Runtime Error Interception:** Scripts may register a callback via `System.SetErrorHandler(fn)` to intercept and recover from VM runtime errors. `System.Exit(code)` stops execution and makes the command-line runner exit with that status; exit requests are not runtime errors and are not passed to the handler.
4. **Interactive REPL:** Supports dual execution modes:
   - **Program Mode (Default):** Silently syntax-checks entered statements and buffers them into an in-memory program listing (`list`, `edit`, `save`, `load`, `run`).
   - **Direct Mode (`!` prefix):** Evaluates lines prefixed with `!` immediately as a scratchpad without modifying the session buffer.