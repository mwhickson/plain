package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"plain/pkg/compiler"
	"plain/pkg/diagnostics"
	"plain/pkg/modules"
	"plain/pkg/parser"
	"plain/pkg/vm"
	"strconv"
	"strings"
	"unicode"
)

func main() {
	if showUsage, help := usageRequest(os.Args); showUsage {
		if help {
			printUsage(os.Stdout)
			return
		}
		printUsage(os.Stderr)
		os.Exit(2)
	}

	if len(os.Args) > 1 {
		filename := os.Args[1]
		data, err := os.ReadFile(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Could not read file %s: %v\n", filename, err)
			os.Exit(1)
		}
		modules.SetScriptPath(filename)
		runSource(string(data))
	} else {
		startREPL()
	}
}

// usageRequest reports whether command-line usage should be printed and
// whether it was requested explicitly with a help flag.
func usageRequest(args []string) (showUsage bool, help bool) {
	if len(args) > 2 {
		return true, false
	}
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		return true, true
	}
	return false, false
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: plain [script.plain]")
	fmt.Fprintln(w, "Run without arguments to start the interactive REPL.")
}

// commandAndArgs splits a REPL line into a lowercased command and the
// remaining input. The operand keeps its original spelling and internal
// spacing so filenames and code are not altered by command normalization.
func commandAndArgs(input string) (cmd string, operand string) {
	trimmed := strings.TrimSpace(input)
	normalized := strings.ToLower(trimmed) // normalize once and reuse for commands
	sep := strings.IndexFunc(trimmed, unicode.IsSpace)
	if sep < 0 {
		return normalized, ""
	}
	normalizedSep := strings.IndexFunc(normalized, unicode.IsSpace)
	if normalizedSep < 0 {
		return normalized, ""
	}
	return normalized[:normalizedSep], strings.TrimSpace(trimmed[sep:])
}

// directSource recognizes a Direct Mode (!) line and returns its source.
func directSource(input string) (source string, direct bool) {
	trimmed := strings.TrimSpace(input)
	if !strings.HasPrefix(trimmed, "!") {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(trimmed, "!")), true
}

// loadLines reads session lines without stripping their leading whitespace.
// Blank or whitespace-only lines are ignored and trailing CR bytes are removed.
func loadLines(data string) []string {
	lines := make([]string, 0)
	for _, raw := range strings.Split(data, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

func runSource(source string) {
	l := parser.NewLexer(source)
	p := parser.NewParser(l)
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		for _, err := range p.ErrorList() {
			fmt.Fprintln(os.Stderr, "Parser error:", diagnostics.Format(err, source))
		}
		os.Exit(1)
	}

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		fmt.Fprintln(os.Stderr, "Compiler error:", diagnostics.Format(err, source))
		os.Exit(1)
	}

	chunk := comp.Bytecode()
	chunk.Source = source
	machine := vm.NewVM(chunk)
	if err := machine.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "VM runtime error:", diagnostics.Format(err, source))
		os.Exit(1)
	}
	if exitCode, requested := machine.ExitCode(); requested {
		os.Exit(exitCode)
	}
}

func startREPL() {
	fmt.Println("PLAIN Programming Language REPL")
	fmt.Println("Type 'help' for a list of commands, or 'exit' to quit.")
	fmt.Println("------------------------------------------------------------")

	var lines []string
	scanner := bufio.NewScanner(os.Stdin)

	executeSession := func() bool {
		source := strings.Join(lines, "\n")
		if strings.TrimSpace(source) == "" {
			return true
		}

		l := parser.NewLexer(source)
		p := parser.NewParser(l)
		program := p.ParseProgram()
		if len(p.Errors()) > 0 {
			for _, err := range p.ErrorList() {
				fmt.Println("Parser error:", diagnostics.Format(err, source))
			}
			return false
		}

		comp := compiler.New()
		if err := comp.Compile(program); err != nil {
			fmt.Println("Compiler error:", diagnostics.Format(err, source))
			return false
		}

		chunk := comp.Bytecode()
		chunk.Source = source
		machine := vm.NewVM(chunk)
		if err := machine.Run(); err != nil {
			fmt.Println("VM runtime error:", diagnostics.Format(err, source))
			return false
		}
		if exitCode, requested := machine.ExitCode(); requested {
			fmt.Printf("Exit status: %d\n", exitCode)
		}

		if val, err := machine.Pop(); err == nil {
			fmt.Println(val.String())
		}
		return true
	}

	for {
		fmt.Print("plain> ")
		if !scanner.Scan() {
			break
		}
		input := scanner.Text()
		cmd, operand := commandAndArgs(input)

		if operand == "" && (cmd == "exit" || cmd == "quit") {
			break
		}
		if cmd == "" {
			continue
		}

		switch cmd {
		case "help":
			fmt.Println("Available REPL Commands:")
			fmt.Println("  help           - Show this help menu")
			fmt.Println("  new            - Clear the current session")
			fmt.Println("  list           - Show code lines in memory")
			fmt.Println("  run            - Execute code currently in memory")
			fmt.Println("  save <file>    - Save session lines to a file")
			fmt.Println("  load <file>    - Load session lines from a file")
			fmt.Println("  edit <line>    - Edit a specific line number (blank to delete)")
			fmt.Println("  !<expression>  - Evaluate immediately in Direct Mode")
			fmt.Println("  exit / quit    - Exit the REPL")

		case "new":
			lines = []string{}
			fmt.Println("Session cleared.")

		case "list":
			if len(lines) == 0 {
				fmt.Println("No code in session.")
			} else {
				for i, l := range lines {
					fmt.Printf("%3d: %s\n", i+1, l)
				}
			}

		case "run":
			fmt.Println("Running session...")
			executeSession()

		case "save":
			if operand == "" {
				fmt.Println("Usage: save <filename>")
				continue
			}
			filename := operand
			data := strings.Join(lines, "\n") + "\n"
			err := os.WriteFile(filename, []byte(data), 0644)
			if err != nil {
				fmt.Println("Error saving file:", err)
			} else {
				fmt.Printf("Saved %d lines to %s\n", len(lines), filename)
			}

		case "load":
			if operand == "" {
				fmt.Println("Usage: load <filename>")
				continue
			}
			filename := operand
			data, err := os.ReadFile(filename)
			if err != nil {
				fmt.Println("Error reading file:", err)
				continue
			}
			lines = loadLines(string(data))
			fmt.Printf("Loaded %d lines from %s. Running session...\n", len(lines), filename)
			executeSession()

		case "edit":
			if operand == "" {
				fmt.Println("Usage: edit <line number>")
				continue
			}
			lineNum, err := strconv.Atoi(strings.Fields(operand)[0])
			if err != nil || lineNum < 1 || lineNum > len(lines) {
				fmt.Printf("Invalid line number. Current session has %d lines.\n", len(lines))
				continue
			}

			idx := lineNum - 1
			fmt.Printf("Current [%d]: %s\n", lineNum, lines[idx])
			fmt.Printf("edit[%d]> ", lineNum)
			if scanner.Scan() {
				newLine := scanner.Text()
				if strings.TrimSpace(newLine) == "" {
					lines = append(lines[:idx], lines[idx+1:]...)
					fmt.Printf("Deleted line %d.\n", lineNum)
				} else {
					lines[idx] = newLine
					fmt.Printf("Updated line %d.\n", lineNum)
				}
				executeSession()
			}

		default:
			// Check if it's a Direct Mode bang-command (e.g. !10 + 10)
			if source, direct := directSource(input); direct {
				if source == "" {
					continue
				}

				l := parser.NewLexer(source)
				p := parser.NewParser(l)
				program := p.ParseProgram()
				if len(p.Errors()) > 0 {
					for _, err := range p.ErrorList() {
						fmt.Println("Parser error:", diagnostics.Format(err, source))
					}
					continue
				}

				comp := compiler.New()
				if err := comp.Compile(program); err != nil {
					fmt.Println("Compiler error:", diagnostics.Format(err, source))
					continue
				}

				chunk := comp.Bytecode()
				chunk.Source = source
				machine := vm.NewVM(chunk)
				if err := machine.Run(); err != nil {
					fmt.Println("VM runtime error:", diagnostics.Format(err, source))
					continue
				}
				if exitCode, requested := machine.ExitCode(); requested {
					fmt.Printf("Exit status: %d\n", exitCode)
				}

				if val, err := machine.Pop(); err == nil {
					fmt.Println(val.String())
				}
			} else {
				// Program Mode: perform a silent syntax check before buffering
				l := parser.NewLexer(input)
				p := parser.NewParser(l)
				_ = p.ParseProgram()
				if len(p.Errors()) > 0 {
					for _, err := range p.ErrorList() {
						fmt.Println("Parser error:", diagnostics.Format(err, input))
					}
					continue // Reject invalid lines from buffer
				}

				lines = append(lines, input)
				fmt.Printf("[%d lines in buffer]\n", len(lines))
			}
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "Error reading input:", err)
	}
}
