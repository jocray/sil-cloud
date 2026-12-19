'use strict';

(function () {
	const LANG_KEY = 'sil_site_lang';
	const LANGS = ['ru', 'en', 'de', 'fr', 'es', 'it'];
	const ATTRS = ['alt', 'title', 'placeholder', 'aria-label', 'content', 'src'];
	let lang = 'en';

	const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));
	const textSel = LANGS.map((l) => '[data-' + l + ']').join(', ');

	function dataKey(l, attr) {
		return (l + '-' + attr).replace(/-([a-z])/g, (m, c) => c.toUpperCase());
	}

	function detectLang() {
		let saved = null;
		try { saved = localStorage.getItem(LANG_KEY); } catch (e) { saved = null; }
		if (saved && LANGS.indexOf(saved) !== -1) return saved;
		const list = (navigator.languages && navigator.languages.length)
			? navigator.languages
			: [navigator.language || 'en'];
		for (const raw of list) {
			const code = String(raw || '').toLowerCase().slice(0, 2);
			if (LANGS.indexOf(code) !== -1) return code;
		}
		return 'en';
	}

	function applyLang(l) {
		if (LANGS.indexOf(l) === -1) l = 'en';
		lang = l;
		document.documentElement.lang = l;
		document.documentElement.dir = 'ltr';
		for (const el of $$(textSel)) {
			const value = el.dataset[l];
			if (value === undefined) continue;
			if (el.hasAttribute('data-i18n-html')) el.innerHTML = value;
			else el.textContent = value;
		}
		for (const attr of ATTRS) {
			const key = dataKey(l, attr);
			const sel = LANGS.map((x) => '[data-' + x + '-' + attr + ']').join(', ');
			for (const el of $$(sel)) {
				const value = el.dataset[key];
				if (value !== undefined) el.setAttribute(attr, value);
			}
		}
		for (const sel of $$('.lang-select')) { if (sel.value !== l) sel.value = l; }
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
		for (const sel of $$('.lang-select')) sel.addEventListener('change', () => applyLang(sel.value));
		for (const btn of $$('.lang-btn')) btn.addEventListener('click', () => applyLang(btn.dataset.lang));
	}

	window.SilI18n = { apply: applyLang, get lang() { return lang; }, langs: LANGS.slice() };

	if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
	else init();
})();