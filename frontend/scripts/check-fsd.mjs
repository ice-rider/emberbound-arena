import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

// The engine is an independent, DOM-free package in this tree; UI depends on it,
// never the other way around. Between UI layers, higher layers may import lower.
const layers = [
  "engine",
  "shared",
  "entities",
  "features",
  "widgets",
  "pages",
  "app",
];
const sliced = new Set(["entities", "features", "widgets", "pages"]);
const source = fileURLToPath(new URL("../src/", import.meta.url));

export function violation(importer, specifier) {
  const [layer, slice] = importer.split("/");
  if (!layers.includes(layer)) return "unknown source layer";
  if (!specifier.startsWith("./") && !specifier.startsWith("../")) {
    return "only relative, checked module imports are supported";
  }
  if (!specifier.endsWith(".js")) return "use explicit .js ESM imports";
  const target = path.posix.normalize(
    path.posix.join(path.posix.dirname(importer), specifier),
  );
  const [other, otherSlice, entry] = target.split("/");
  if (!layers.includes(other)) return "import resolves outside a known layer";
  if (layers.indexOf(other) > layers.indexOf(layer))
    return "a lower layer cannot import a higher one";
  if (layer === other && slice !== otherSlice && sliced.has(layer))
    return "peer slices cannot import each other";
  if (
    layer !== other &&
    sliced.has(other) &&
    (entry !== "index.js" || target.split("/").length !== 3)
  )
    return "import through the slice public API (index.js)";
  return null;
}

function dependencies(node) {
  if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node))
    return node.moduleSpecifier;
  if (
    ts.isCallExpression(node) &&
    (node.expression.kind === ts.SyntaxKind.ImportKeyword ||
      (ts.isIdentifier(node.expression) && node.expression.text === "require"))
  )
    return node.arguments[0];
  if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument))
    return node.argument.literal;
}

export function inspect(filename, content) {
  const tree = ts.createSourceFile(
    filename,
    content,
    ts.ScriptTarget.Latest,
    true,
  );
  const errors = [];
  if (!layers.includes(filename.split("/")[0]))
    errors.push(filename + ": unknown source layer");
  function visit(node) {
    const dependency = dependencies(node);
    if (dependency) {
      const problem = ts.isStringLiteralLike(dependency)
        ? violation(filename, dependency.text)
        : "computed imports cannot be checked";
      if (problem) {
        const { line } = tree.getLineAndCharacterOfPosition(
          node.getStart(tree),
        );
        errors.push(
          `${filename}:${line + 1} ${dependency.getText(tree)}: ${problem}`,
        );
      }
    }
    ts.forEachChild(node, visit);
  }
  visit(tree);
  return errors;
}

async function sourceFiles(root) {
  const entries = await readdir(root, { withFileTypes: true });
  const result = [];
  for (const entry of entries) {
    const file = path.join(root, entry.name);
    if (entry.isDirectory()) result.push(...(await sourceFiles(file)));
    else if (entry.name.endsWith(".ts")) result.push(file);
  }
  return result.sort();
}

if (
  process.argv[1] &&
  path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  const files = await sourceFiles(source);
  if (!files.length) throw Error("No TypeScript sources to inspect");
  const failures = [];
  for (const file of files)
    failures.push(
      ...inspect(
        path.relative(source, file).split(path.sep).join("/"),
        await readFile(file, "utf8"),
      ),
    );
  if (failures.length) {
    console.error(failures.join("\n"));
    process.exitCode = 1;
  } else
    console.log(
      `Checked FSD boundaries across ${files.length} TypeScript modules.`,
    );
}
