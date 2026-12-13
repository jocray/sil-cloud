/* SIL Cloud — сайт JOCRAY Lab. Модуль 1/2: локализация RU/EN.
 * Переключает текст (data-ru / data-en), атрибуты (alt, title, placeholder,
 * aria-label, content, src — включая баннер silcloud-banner_ru.png <-> silcloud-banner.png),
 * <html lang> и активную кнопку языка. Выбор хранится в localStorage.
 * Текущий язык доступен другим модулям через window.SilI18n.lang. */
'use strict';
(function () {
  const LANG_KEY = 'sil_site_lang';
  const LANGS = ['ru', 'en'];
  const ATTRS = ['alt', 'title', 'placeholder', 'aria-label', 'content', 'src'];

  let lang = 'ru';

  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));

  function dataKey(l, attr) {
    return (l + '-' + attr).replace(/-([a-z])/g, (m, c) => c.toUpperCase());
  }

  function detectLang() {
    let saved = null;
    try { saved = localStorage.getItem(LANG_KEY); } catch (e) { /* приватный режим */ }
    if (saved && LANGS.indexOf(saved) !== -1) return saved;
    const list = (navigator.languages && navigator.languages.length)
      ? navigator.languages
      : [navigator.language || 'ru'];
    return list.some((x) => /^ru/i.test(x || '')) ? 'ru' : 'en';
  }

  function applyLang(l) {
    if (LANGS.indexOf(l) === -1) l = 'ru';
    lang = l;
    document.documentElement.lang = l;
    for (const el of $$('[data-ru], [data-en]')) {
      const value = el.dataset[l];
      if (value === undefined) continue;
      if (el.hasAttribute('data-i18n-html')) el.innerHTML = value;
      else el.textContent = value;
    }
    for (const attr of ATTRS) {
      const key = dataKey(l, attr);
      for (const el of $$('[data-ru-' + attr + '], [data-en-' + attr + ']')) {
        const value = el.dataset[key];
        if (value !== undefined) el.setAttribute(attr, value);
      }
    }
    for (const btn of $$('.lang-btn')) {
      const on = btn.dataset.lang === l;
      btn.classList.toggle('active', on);
      btn.setAttribute('aria-pressed', on ? 'true' : 'false');
    }
    try { localStorage.setItem(LANG_KEY, l); } catch (e) { /* приватный режим */ }
    document.dispatchEvent(new CustomEvent('sil:lang', { detail: { lang: l } }));
  }

  function init() {
    applyLang(detectLang());
    for (const btn of $$('.lang-btn')) {
      btn.addEventListener('click', () => applyLang(btn.dataset.lang));
    }
  }

  window.SilI18n = {
    apply: applyLang,
    get lang() { return lang; },
  };

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();