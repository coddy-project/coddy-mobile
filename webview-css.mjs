import { readFileSync, writeFileSync } from 'node:fs';
import postcss from 'postcss';

// WebView 113 can drop color-mix(...var(...)...) from a shorthand and
// paint borders and shadows in currentColor. Resolve the whole value in
// the same rule so theme variables still follow the element's cascade.
const file = 'styles.css';
const css = postcss.parse(readFileSync(file, 'utf8'), { from: file });
// Older agent releases leave a native button frame around the viewport.
css.walkRules(/^\.provider-picker-(host \.backdrop|panel)$/, rule => {
  if (rule.selector === '.provider-picker-panel' && !rule.nodes.some(d => d.prop === 'border')) return;
  rule.walkDecls('border', decl => decl.remove());
  rule.append({ prop: 'border', value: '0' });
});
let index = 0;
css.walkDecls(/^(?:box-shadow|text-shadow|border(?:-top|-bottom|-left|-right)?|outline)$/, decl => {
  if (!/color-mix\(.*var\(/s.test(decl.value)) return;
  const prop = `--webview-mix-${++index}`;
  decl.cloneBefore({ prop, important: false });
  decl.value = `var(${prop})`;
});
writeFileSync(file, css.toString());
