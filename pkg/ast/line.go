package ast

import (
	"plain/pkg/token"
	"reflect"
)

// NodeLine returns the 1-based source line recorded on an AST node. All
// concrete nodes embed token.Token; reflection keeps this helper from needing
// a large type switch that must be updated for every new node.
func NodeLine(node Node) int {
	if node == nil {
		return 0
	}
	value := reflect.ValueOf(node)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return 0
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return 0
	}
	field := value.FieldByName("Token")
	if !field.IsValid() || !field.CanInterface() {
		return 0
	}
	tok, ok := field.Interface().(token.Token)
	if !ok {
		return 0
	}
	return tok.Line
}
