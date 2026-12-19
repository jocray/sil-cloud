'use strict';

let TOKEN = localStorage.getItem('sil_token') || '';
let NODE = localStorage.getItem('sil_node') || '';
let toastTimer = null;

function $(s) { return document.querySelector(s); }

function h(tag, attrs, ...kids) {
	const n = document.createElement(tag);
	if (attrs) {
		for (const [k, v] of Object.entries(attrs)) {
			if (v === null || v === undefined) continue;
			if (k === 'class') n.className = v;
			else if (k === 'text') n.textContent = v;
			else if (k.startsWith('on')) n.addEventListener(k.slice(2), v);
			else n.setAttribute(k, v);
		}
	}
	for (const kid of kids.flat(Infinity)) {
		if (kid === null || kid === undefined || kid === false) continue;
		n.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
	}
	return n;
}

function toast(msg, isErr) {
	const el = $('#toast');
	el.textContent = msg;
	el.className = 'toast' + (isErr ? ' toast-err' : '');
	clearTimeout(toastTimer);
	toastTimer = setTimeout(() => el.classList.add('hidden'), 3200);
}

function fmtMB(bytes) { return (bytes / 1048576).toFixed(1); }

function fmtSize(n) {
	if (n >= 1048576) return (n / 1048576).toFixed(1) + ' ' + t('mb');
	if (n >= 1024) return (n / 1024).toFixed(1) + ' ' + t('kb');
	return n + ' ' + t('b');
}

function fmtDur(sec) {
	if (!sec || sec <= 0) return '—';
	const d = Math.floor(sec / 86400), hh = Math.floor(sec % 86400 / 3600),
		m = Math.floor(sec % 3600 / 60), s = sec % 60;
	if (d) return d + t('dd') + ' ' + hh + t('dh');
	if (hh) return hh + t('dh') + ' ' + m + t('dm');
	if (m) return m + t('dm') + ' ' + s + t('ds');
	return s + t('ds');
}

function fmtTime(iso) {
	const d = new Date(iso);
	return d.toLocaleTimeString(timeLocale(), { hour12: false });
}

function encPath(p) { return p.split('/').map(encodeURIComponent).join('/'); }

function withNode(url) {
	if (!NODE) return url;
	return url + (url.includes('?') ? '&' : '?') + 'node=' + encodeURIComponent(NODE);
}

async function api(path, opts = {}) {
	const headers = Object.assign({}, opts.headers);
	if (TOKEN) headers['Authorization'] = 'Bearer ' + TOKEN;
	if (NODE) headers['X-SIL-Node'] = NODE;
	const r = await fetch(path, Object.assign({}, opts, { headers }));
	if (r.status === 401) {
		showGate();
		const err = new Error(t('errToken'));
		err.silAuth = true;
		throw err;
	}
	if (r.status === 204) return null;
	let j = null;
	try { j = await r.json(); } catch (e) { j = null; }
	if (!r.ok) throw new Error((j && j.error) || ('HTTP ' + r.status));
	return j;
}