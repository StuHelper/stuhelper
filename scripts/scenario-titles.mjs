import { execFileSync } from 'node:child_process';
import ts from 'typescript';

const testNames = new Set(['test', 'it', 'memberTest']);

function testCallee(expression) {
  if (ts.isCallExpression(expression) && ts.isPropertyAccessExpression(expression.expression) &&
      expression.expression.name.text === 'each') {
    return expression.expression.expression;
  }
  return expression;
}

export function scenarioTitles(file, source) {
  const titles = new Set();
  if (file.endsWith('.py')) {
    const methods = execFileSync('python3', ['-I', '-c', `import ast, json, sys
classes = (node for node in ast.parse(sys.stdin.read()).body if isinstance(node, ast.ClassDef))
print(json.dumps([cls.name + '.' + method.name for cls in classes for method in cls.body
                  if isinstance(method, ast.FunctionDef) and method.name.startswith('test_')]))`], { input: source, encoding: 'utf8' });
    return new Set(JSON.parse(methods));
  }
  if (file.endsWith('_test.go')) {
    // Go raw strings, interpreted literals and comments can contain entire fake declarations.
    const code = source.replace(/\/\/[^\n]*|\/\*[\s\S]*?\*\/|`[^`]*`|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'/g, token =>
      token.startsWith('/') ? ' ' : '""');
    for (const match of code.matchAll(/^\s*func\s+(Test[A-Za-z0-9_]+)\s*\(\s*\w+\s+\*testing\.T\s*\)\s*\{/gm)) titles.add(match[1]);
    return titles;
  }
  const tree = ts.createSourceFile(file, source, ts.ScriptTarget.Latest);
  const names = new Set(testNames);
  for (const statement of tree.statements) {
    if (!ts.isImportDeclaration(statement) || statement.importClause?.isTypeOnly) continue;
    const imports = statement.importClause?.namedBindings;
    if (!imports || !ts.isNamedImports(imports)) continue;
    for (const { name, propertyName, isTypeOnly } of imports.elements) {
      if (!isTypeOnly && propertyName && testNames.has(propertyName.text)) names.add(name.text);
    }
  }
  function disabled(call) {
    if (ts.isPropertyAccessExpression(call.expression) &&
        ['skip', 'todo', 'fixme'].includes(call.expression.name.text)) return true;
    const options = call.arguments[1];
    if (options && ts.isObjectLiteralExpression(options) && options.properties.some(prop =>
      ts.isPropertyAssignment(prop) && ['skip', 'todo'].includes(prop.name.getText(tree)) &&
      prop.initializer.kind === ts.SyntaxKind.TrueKeyword)) return true;
    const body = call.arguments.at(-1)?.body;
    return body && ts.isBlock(body) && body.statements.some(stmt =>
      ts.isExpressionStatement(stmt) && ts.isCallExpression(stmt.expression) &&
      ts.isPropertyAccessExpression(stmt.expression.expression) &&
      ['skip', 'fixme'].includes(stmt.expression.expression.name.text) &&
      (stmt.expression.arguments.length === 0 || stmt.expression.arguments[0].kind === ts.SyntaxKind.TrueKeyword));
  }
  function visit(node) {
    if (ts.isCallExpression(node) && disabled(node)) return;
    if (ts.isCallExpression(node) && node.arguments.length >= 2) {
      const callee = testCallee(node.expression);
      if (ts.isIdentifier(callee) && names.has(callee.text)) {
        const title = node.arguments[0];
        if (ts.isStringLiteralLike(title)) titles.add(title.text);
        if (ts.isTemplateExpression(title) && title.templateSpans.length === 1) {
          const [span] = title.templateSpans;
          if (title.head.text.endsWith(' (') && ts.isIdentifier(span.expression) &&
              span.expression.text === 'locale' && span.literal.text === ')') {
            titles.add(title.head.text.slice(0, -2));
          }
        }
      }
    }
    ts.forEachChild(node, visit);
  }
  visit(tree);
  return titles;
}
