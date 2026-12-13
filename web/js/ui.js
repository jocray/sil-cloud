/* SIL Cloud — сайт JOCRAY Lab. Модуль 2/2: интерфейс.
 * Мобильное меню, подсветка текущей страницы, тень шапки при скролле,
 * вкладки документации (#docs-N + hashchange), копирование в буфер с toast,
 * плавное появление блоков при скролле. Язык переключает i18n.js. */
'use strict';
(function () {
  document.documentElement.classList.add('js');

  const COPY = {
    ru: {
      idle: 'Копировать',
      done: 'Скопировано ✓',
      fail: 'Ошибка',
      toastOk: 'Команда скопирована в буфер обмена',
      toastFail: 'Не удалось скопировать — выделите текст вручную',
    },
    en: {
      idle: 'Copy',
      done: 'Copied ✓',
      fail: 'Failed',
      toastOk: 'Command copied to clipboard',
      toastFail: 'Copy failed — select the text manually',
    },
  };

  let toastTimer = null;
  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));
  const curLang = () => (window.SilI18n && window.SilI18n.lang) || document.documentElement.lang || 'ru';
  const reduceMotion = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  /* ---------- toast ---------- */
  function toast(msg, isErr) {
    const box = $('#toast');
    if (!box) return;
    box.textContent = msg;
    box.classList.toggle('toast-err', !!isErr);
    box.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => box.classList.remove('show'), 2600);
  }

  /* ---------- копирование кода ---------- */
  async function writeClipboard(text) {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return;
    }
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.top = '-1000px';
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(ta);
    if (!ok) throw new Error('execCommand copy failed');
  }

  function initCopy() {
    for (const btn of $$('.copy-btn')) {
      btn.addEventListener('click', async () => {
        const block = btn.closest('.code-block');
        const code = block && block.querySelector('pre code');
        if (!code) return;
        const text = code.textContent.replace(/\n$/, '');
        const dict = COPY[curLang()] || COPY.ru;
        try {
          await writeClipboard(text);
          btn.textContent = dict.done;
          btn.classList.add('copied');
          toast(dict.toastOk, false);
        } catch (e) {
          btn.textContent = dict.fail;
          toast(dict.toastFail, true);
        }
        clearTimeout(btn._resetTimer);
        btn._resetTimer = setTimeout(() => {
          btn.classList.remove('copied');
          btn.textContent = btn.dataset[curLang()] || dict.idle;
        }, 1800);
      });
    }
  }

  /* ---------- вкладки документации ---------- */
  function initTabs() {
    const tabs = $$('.tab');
    const panes = $$('.pane');
    if (!tabs.length) return;

    function activate(i, opts) {
      const o = opts || {};
      tabs.forEach((tab, k) => {
        const on = k === i;
        tab.classList.toggle('active', on);
        tab.setAttribute('aria-selected', on ? 'true' : 'false');
        tab.tabIndex = on ? 0 : -1;
      });
      panes.forEach((pane, k) => pane.classList.toggle('active', k === i));
      if (o.hash) {
        try { history.replaceState(null, '', '#docs-' + i); } catch (e) { location.hash = '#docs-' + i; }
      }
      if (o.focus) tabs[i].focus();
      if (o.scroll) {
        const docs = $('#docs');
        if (docs) docs.scrollIntoView({ behavior: reduceMotion() ? 'auto' : 'smooth', block: 'start' });
      }
    }

    tabs.forEach((tab, i) => {
      tab.addEventListener('click', () => activate(i, { hash: true }));
      tab.addEventListener('keydown', (e) => {
        let next = null;
        if (e.key === 'ArrowRight') next = (i + 1) % tabs.length;
        else if (e.key === 'ArrowLeft') next = (i - 1 + tabs.length) % tabs.length;
        else if (e.key === 'Home') next = 0;
        else if (e.key === 'End') next = tabs.length - 1;
        if (next === null) return;
        e.preventDefault();
        activate(next, { hash: true, focus: true });
      });
    });

    for (const el of $$('[data-doc-tab]')) {
      el.addEventListener('click', (e) => {
        e.preventDefault();
        const i = parseInt(el.dataset.docTab, 10) || 0;
        activate(i, { hash: true, scroll: true });
      });
    }

    function fromHash(scroll) {
      const match = /^#docs-(\d+)$/.exec(location.hash);
      if (!match) return;
      const i = Math.min(parseInt(match[1], 10), tabs.length - 1);
      activate(i, {});
      if (scroll) {
        const docs = $('#docs');
        if (docs) setTimeout(() => docs.scrollIntoView({ behavior: 'auto', block: 'start' }), 0);
      }
    }
    fromHash(true);
    window.addEventListener('hashchange', () => fromHash(false));
  }

  /* ---------- мобильное меню ---------- */
  function initMenu() {
    const btn = $('#menuBtn');
    const nav = $('#siteNav');
    if (!btn || !nav) return;
    function setOpen(open) {
      nav.classList.toggle('open', open);
      btn.classList.toggle('open', open);
      btn.setAttribute('aria-expanded', open ? 'true' : 'false');
      document.body.classList.toggle('nav-open', open);
    }
    btn.addEventListener('click', () => setOpen(!nav.classList.contains('open')));
    for (const link of $$('a', nav)) link.addEventListener('click', () => setOpen(false));
    document.addEventListener('keydown', (e) => { if (e.key === 'Escape') setOpen(false); });
    document.addEventListener('click', (e) => {
      if (!nav.classList.contains('open')) return;
      if (nav.contains(e.target) || btn.contains(e.target)) return;
      setOpen(false);
    });
    window.addEventListener('resize', () => { if (window.innerWidth > 960) setOpen(false); });
  }

  /* ---------- шапка и активная страница ---------- */
  function pageKey(pathname) {
    const last = pathname.split('/').pop();
    return last === '' ? 'index.html' : last;
  }

  function initHeader() {
    const header = $('.site-header');
    const onScroll = () => { if (header) header.classList.toggle('scrolled', window.scrollY > 8); };
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });

    const current = pageKey(location.pathname);
    for (const link of $$('.site-nav a[href]')) {
      const href = link.getAttribute('href');
      if (/^(https?:)?\/\//.test(href) || href.charAt(0) === '#') continue;
      const url = new URL(href, location.href);
      link.classList.toggle('active', pageKey(url.pathname) === current);
    }
  }

  /* ---------- появление блоков ---------- */
  function initReveal() {
    const items = $$('.reveal');
    if (!items.length) return;
    if (reduceMotion() || !('IntersectionObserver' in window)) {
      for (const el of items) el.classList.add('visible');
      return;
    }
    const observer = new IntersectionObserver((entries, obs) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        entry.target.classList.add('visible');
        obs.unobserve(entry.target);
      }
    }, { rootMargin: '0px 0px -8% 0px', threshold: 0.08 });
    for (const el of items) observer.observe(el);
  }

  /* ---------- инициализация ---------- */
  function init() {
    initMenu();
    initHeader();
    initTabs();
    initCopy();
    initReveal();
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();