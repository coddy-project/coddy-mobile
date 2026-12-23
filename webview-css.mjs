import { readFileSync, writeFileSync } from 'node:fs';
import postcss from 'postcss';

// WebView 113 can drop color-mix(...var(...)...) from a shorthand and
// paint borders and shadows in currentColor. Resolve the whole value in
// the same rule so theme variables still follow the element's cascade.
const file = 'styles.css';
const css = postcss.parse(readFileSync(file, 'utf8'), { from: file });
let index = 0;
css.walkDecls(/^(?:box-shadow|text-shadow|border(?:-top|-bottom|-left|-right)?|outline)$/, decl => {
  if (!/color-mix\(.*var\(/s.test(decl.value)) return;
  const prop = `--webview-mix-${++index}`;
  decl.cloneBefore({ prop, important: false });
  decl.value = `var(${prop})`;
});
writeFileSync(file, css.toString());
