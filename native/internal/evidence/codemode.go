//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"strings"

	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
)

// Codex code mode records one custom call containing JavaScript. Recognize
// only direct top-level invocations with literal arguments. Never evaluate
// session data, resolve source maps, or walk strings, helpers or branches.
func codeCalls(events []Event, root, base, input string, at int64) []Event {
	if len(input) > 128<<10 || !strings.Contains(input, "tools.") {
		return events
	}
	program, err := parser.ParseFile(nil, "", "async function cell(){\n"+input+"\n}", 0, parser.WithDisableSourceMaps)
	if err != nil || len(program.Body) != 1 {
		return events
	}
	fn, ok := program.Body[0].(*ast.FunctionDeclaration)
	if !ok {
		return events
	}
	for _, stmt := range fn.Function.Body.List {
		var expr ast.Expression
		switch s := stmt.(type) {
		case *ast.ExpressionStatement:
			expr = s.Expression
		case *ast.VariableStatement:
			if len(s.List) == 1 {
				expr = s.List[0].Initializer
			}
		case *ast.LexicalDeclaration:
			if len(s.List) == 1 {
				expr = s.List[0].Initializer
			}
		case *ast.ReturnStatement, *ast.ThrowStatement:
			return events
		}
		invoke := toolCall(expr)
		if invoke == nil || len(invoke.ArgumentList) != 1 {
			continue
		}
		target, ok := invoke.Callee.(*ast.DotExpression)
		if !ok {
			continue
		}
		obj, ok := target.Left.(*ast.Identifier)
		if !ok || obj.Name != "tools" {
			continue
		}
		name := target.Identifier.Name.String()
		arg := invoke.ArgumentList[0]
		switch name {
		case "exec_command":
			if a, ok := literalCommand(arg); ok {
				events = appendInvocation(events, root, base, name, a, at, 0)
			}
		case "apply_patch":
			events = appendInvocation(events, root, base, name, arguments{Input: literalString(arg)}, at, 0)
		}
	}
	return events
}

func toolCall(expr ast.Expression) *ast.CallExpression {
	for {
		switch e := expr.(type) {
		case *ast.AwaitExpression:
			expr = e.Argument
		case *ast.DotExpression:
			expr = e.Left
		case *ast.CallExpression:
			if id, ok := e.Callee.(*ast.Identifier); ok && id.Name == "text" && len(e.ArgumentList) == 1 {
				expr = e.ArgumentList[0]
				continue
			}
			return e
		default:
			return nil
		}
	}
}

func literalCommand(expr ast.Expression) (arguments, bool) {
	obj, ok := expr.(*ast.ObjectLiteral)
	var args arguments
	if !ok {
		return args, false
	}
	for _, item := range obj.Value {
		prop, ok := item.(*ast.PropertyKeyed)
		if !ok || prop.Computed {
			return args, false
		}
		key := literalString(prop.Key)
		if id, ok := prop.Key.(*ast.Identifier); ok {
			key = id.Name.String()
		}
		switch key {
		case "cmd":
			args.Cmd = literalString(prop.Value)
		case "workdir":
			args.Workdir = literalString(prop.Value)
			if args.Workdir == "" {
				return args, false
			}
		}
	}
	return args, true
}

func literalString(expr ast.Expression) string {
	switch s := expr.(type) {
	case *ast.StringLiteral:
		return s.Value.String()
	case *ast.TemplateLiteral:
		if s.Tag == nil && len(s.Expressions) == 0 && len(s.Elements) == 1 {
			return s.Elements[0].Parsed.String()
		}
	}
	return ""
}
