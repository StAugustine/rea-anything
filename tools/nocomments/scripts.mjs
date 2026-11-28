import ts from "typescript";

const chunks = [];
for await (const chunk of process.stdin) chunks.push(chunk);
const sources = JSON.parse(Buffer.concat(chunks).toString("utf8") || "[]");

const scriptKind = (file) => {
  if (file.endsWith(".tsx")) return ts.ScriptKind.TSX;
  if (file.endsWith(".jsx")) return ts.ScriptKind.JSX;
  if (/\.(js|mjs|cjs)$/.test(file)) return ts.ScriptKind.JS;
  return ts.ScriptKind.TS;
};

const violations = [];

for (const { file, content } of sources) {
  const sf = ts.createSourceFile(file, content, ts.ScriptTarget.Latest, true, scriptKind(file));
  const seen = new Set();
  const record = (ranges) => {
    for (const r of ranges ?? []) {
      if (seen.has(r.pos)) continue;
      seen.add(r.pos);
      const text = content.slice(r.pos, r.end);
      const { line } = sf.getLineAndCharacterOfPosition(r.pos);
      violations.push({ file, line: line + 1, text: text.split("\n")[0] + (text.includes("\n") ? " …" : "") });
    }
  };
  const visit = (node) => {
    record(ts.getLeadingCommentRanges(content, node.pos));
    record(ts.getTrailingCommentRanges(content, node.end));
    if (ts.isJsxExpression(node) && !node.expression) {
      record(ts.getLeadingCommentRanges(content, node.pos + 1));
    }
    for (const child of node.getChildren(sf)) visit(child);
  };
  visit(sf);
}

violations.sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line);
process.stdout.write(JSON.stringify(violations));
