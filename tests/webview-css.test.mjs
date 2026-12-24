import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const css = readFileSync(process.argv[2], 'utf8');

test('Android WebView keeps the permission shadow and preview border colors', () => {
  for (const [selector, property] of [
    ['.permission-prompt-card', 'box-shadow'],
    ['.permission-preview-bar', 'border'],
  ]) {
    const rule = css.split(`${selector}{`)[1]?.split('}')[0];
    assert.ok(rule, `missing ${selector}`);
    const value = rule.split(';').find(d => d.startsWith(`${property}:`));
    assert.match(value, /:var\(--webview-mix-\d+\)$/);
    const variable = value.slice(value.indexOf('(') + 1, -1);
    assert.ok(rule.includes(`${variable}:`), `missing local value for ${property}`);
    assert.match(rule, /color-mix\(in srgb,var\(--/);
  }
});

test('the provider picker has no viewport or panel frame', () => {
  for (const selector of ['.provider-picker-host .backdrop', '.provider-picker-panel']) {
    const rule = css.split(`${selector}{`)[1]?.split('}')[0];
    assert.match(rule, /(?:^|;)border:\s*(?:0|none)(?:;|$)/, selector);
  }
});
