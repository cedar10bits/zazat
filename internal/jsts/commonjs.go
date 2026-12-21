package jsts

import (
	"github.com/cedar10bits/zazat/internal/definition"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
)

func assignmentValue(n *ast.Node, visit func(*ast.Node)) *ast.Node {
	for {
		n = unwrap(n)
		switch kindOf(n) {
		case ast.KindParenthesizedExpression:
			n = n.Expression()
		case ast.KindBinaryExpression:
			bin := n.AsBinaryExpression()
			if bin.OperatorToken.Kind != ast.KindEqualsToken {
				return n
			}
			if visit != nil {
				visit(n)
			}
			n = bin.Right
		default:
			return n
		}
	}
}

func (f *source) exportAlias(n *ast.Node) bool {
	if kindOf(n) != ast.KindIdentifier {
		return false
	}
	name := f.name(n)
	if name == "exports" || name == "module" || name == "" {
		return false
	}
	f.exportNames[name] = true
	return true
}

func (f *source) exportValue(n *ast.Node) (*ast.Node, bool) {
	alias := false
	value := assignmentValue(n, func(a *ast.Node) {
		if f.exportAlias(a.AsBinaryExpression().Left) {
			alias = true
		}
	})
	if kindOf(value) == ast.KindIdentifier {
		switch name := f.name(value); name {
		case "undefined", "NaN", "Infinity":
		default:
			f.exportNames[name] = true
			alias = true
		}
	}
	return value, alias
}

func (f *source) containerName(n *ast.Node) string {
	switch kindOf(n) {
	case ast.KindIdentifier:
		return f.name(n)
	case ast.KindPropertyAccessExpression:
		base, name := f.containerName(n.Expression()), f.name(n.Name())
		if base != "" && name != "" {
			return base + "." + name
		}
	}
	return ""
}

func (f *source) assignment(n *ast.Node) {
	if f.x.kind != parser.JS {
		return
	}
	bin := n.AsBinaryExpression()
	switch ast.GetAssignmentDeclarationKind(n) {
	case ast.JSDeclarationKindExportsProperty:
		value, alias := f.exportValue(bin.Right)
		if !alias {
			f.assigned(n, bin.Left.Name(), value, "")
		}
	case ast.JSDeclarationKindModuleExports:
		value, alias := f.exportValue(bin.Right)
		if alias {
			return
		}
		switch kindOf(value) {
		case ast.KindObjectLiteralExpression:
			f.objectMembers(value, "")
		case ast.KindClassExpression, ast.KindFunctionExpression:
			f.assigned(n, value.Name(), value, "")
		}
	case ast.JSDeclarationKindProperty:
		if kindOf(bin.Left) != ast.KindPropertyAccessExpression {
			return
		}
		target := bin.Left.Expression()
		value := assignmentValue(bin.Right, nil)
		if ast.IsPrototypeAccess(bin.Left) && kindOf(value) == ast.KindObjectLiteralExpression {
			if container := f.containerName(target); container != "" {
				f.objectMembers(value, container)
			}
			return
		}
		if kindOf(target) == ast.KindPropertyAccessExpression && ast.IsPrototypeAccess(target) {
			target = target.Expression()
		} else if functionKind(value) == "" && kindOf(value) != ast.KindClassExpression {
			return
		}
		if container := f.containerName(target); container != "" {
			f.assigned(n, bin.Left.Name(), value, container)
		}
	}
}

func (f *source) objectMembers(n *ast.Node, container string) {
	for _, member := range n.AsObjectLiteralExpression().Properties.Nodes {
		if reparsed(member) {
			continue
		}
		switch member.Kind {
		case ast.KindShorthandPropertyAssignment:
			if container == "" {
				f.exportAlias(member.Name())
			} else {
				f.assigned(member, member.Name(), member.Name(), container)
			}
		case ast.KindPropertyAssignment:
			var value *ast.Node
			if container == "" && (kindOf(member.Name()) == ast.KindIdentifier || kindOf(member.Name()) == ast.KindStringLiteral) {
				var alias bool
				value, alias = f.exportValue(member.Initializer())
				if alias {
					continue
				}
			} else {
				value = assignmentValue(member.Initializer(), nil)
			}
			f.assigned(member, member.Name(), value, container)
		case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
			f.assigned(member, member.Name(), member, container)
		}
	}
}

func (f *source) assigned(n, name, value *ast.Node, container string) {
	text := f.name(name)
	if kindOf(name) != ast.KindIdentifier || value == nil {
		return
	}
	if container == "" && (text == "__esModule" || ast.IsVoidZero(value)) {
		return
	}
	kind, subkind := definition.Variable, "assignment"
	if container != "" {
		kind = definition.Field
	}
	fn := functionKind(value)
	switch value.Kind {
	case ast.KindMethodDeclaration:
		fn = "method"
	case ast.KindGetAccessor:
		fn = "getter"
	case ast.KindSetAccessor:
		fn = "setter"
	}
	end := f.headEnd(value)
	if fn != "" {
		kind, subkind = definition.Function, fn
		if container != "" {
			kind = definition.Method
		}
	} else if value.Kind == ast.KindClassExpression {
		kind, subkind = definition.Type, "class"
		end = f.aggregateEnd(value)
	}
	d := f.emit(n, f.start(name), text, container, kind, subkind, f.render(n, f.start(n), end), "")
	if d == nil {
		return
	}
	d.Exported = true
	d.ContainerImplied = container != "" && n.Kind == ast.KindBinaryExpression
	if kind == definition.Type {
		f.aggregateMembers(value, d.QualifiedName())
	}
}

func (f *source) variableExport(n *ast.Node) {
	if f.x.kind != parser.JS {
		return
	}
	exported, moduleExports := false, false
	value := assignmentValue(n.Initializer(), func(a *ast.Node) {
		switch ast.GetAssignmentDeclarationKind(a) {
		case ast.JSDeclarationKindModuleExports:
			exported, moduleExports = true, true
		case ast.JSDeclarationKindExportsProperty:
			exported = true
		}
	})
	if exported {
		f.exportAlias(n.Name())
	}
	if moduleExports && kindOf(value) == ast.KindObjectLiteralExpression {
		f.objectMembers(value, "")
	}
}
