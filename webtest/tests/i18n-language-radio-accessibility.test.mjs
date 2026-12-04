import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';

const read = file => readFileSync(new URL('../../web/' + file, import.meta.url), 'utf8');

test('English language radios have unique accessible names while preserving EN and Chinese selectors', async t => {
  const dom = new JSDOM(`<!doctype html><html><body>
    <div id="langToggle" class="lang-switch" role="radiogroup" data-i18n-skip>
      <button role="radio" data-lang-value="zh" aria-checked="false">中</button>
      <button role="radio" data-lang-value="en" aria-checked="true">EN</button>
      <button role="radio" data-lang-value="vi" aria-checked="false" lang="vi" aria-label="Tiếng Việt (bản xem trước)">VI</button>
    </div>
  </body></html>`, { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
  t.after(() => dom.window.close());
  const { window } = dom;
  window.localStorage.setItem('loopforge.lang', 'en');
  for (const file of ['boot.js', 'i18n-en.js', 'i18n.js']) {
    new vm.Script(read(file), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  await new Promise(resolve => setTimeout(resolve, 25));
  const radios = [...window.document.querySelectorAll('#langToggle [role="radio"]')];
  const names = Object.fromEntries(radios.map(radio => [radio.dataset.langValue, radio.getAttribute('aria-label') ?? radio.textContent.trim()]));
  assert.equal(window.document.documentElement.lang, 'en');
  assert.equal(radios.filter(radio => radio.getAttribute('aria-checked') === 'true').length, 1);
  assert.match(names.en, /EN/);
  assert.match(names.zh, /中/);
  assert.match(names.vi, /VI/);
  assert.equal(radios.filter(radio => /EN/i.test(radio.getAttribute('aria-label') ?? radio.textContent)).length, 1,
    'Playwright getByRole(radio, { name: "EN" }) must match exactly one radio');
});
