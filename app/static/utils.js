/* SIL Cloud — консоль JOCRAY Lab. Модуль 1/3: утилиты и общее состояние.
 * DOM-хелперы, форматтеры, API-клиент, токен (TOKEN) и выбранный узел (NODE).
 * Подключается первым; глобальные функции используют dialogs.js, app.js, cluster.js. */
'use strict';

let TOKEN = localStorage.getItem('sil_token') || '';
let NODE = localStorage.getItem('sil_node') || '';   // '' = локальный хост
let toastTimer = null;

const STATE_RU = { running: 'работает', stopped: 'остановлена', stopping: 'остановка…', crashed: 'авария' };

/* ---------- DOM ---------- */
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
  const t = $('#toast');
  t.textContent = msg;
  t.className = 'toast' + (isErr ? ' toast-err' : '');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.add('hidden'), 3200);
}

/* ---------- форматтеры ---------- */
function fmtMB(bytes) { return (bytes / 1048576).toFixed(1); }

function fmtSize(n) {
  if (n >= 1048576) return (n / 1048576).toFixed(1) + ' МБ';
  if (n >= 1024) return (n / 1024).toFixed(1) + ' КБ';
  return n + ' Б';
}

function fmtDur(sec) {
  if (!sec || sec <= 0) return '—';
  const d = Math.floor(sec / 86400), hh = Math.floor(sec % 86400 / 3600),
    m = Math.floor(sec % 3600 / 60), s = sec % 60;
  if (d) return d + 'д ' + hh + 'ч';
  if (hh) return hh + 'ч ' + m + 'м';
  if (m) return m + 'м ' + s + 'с';
  return s + 'с';
}

function fmtTime(iso) {
  const d = new Date(iso);
  return d.toLocaleTimeString('ru-RU', { hour12: false });
}

function encPath(p) { return p.split('/').map(encodeURIComponent).join('/'); }

// withNode — для навигационных ссылок (скачивание, экспорт, открытие приложения):
// заголовки там не поставить, узел передаётся query-параметром.
function withNode(url) {
  if (!NODE) return url;
  return url + (url.includes('?') ? '&' : '?') + 'node=' + encodeURIComponent(NODE);
}

/* ---------- API-клиент ---------- */
async function api(path, opts = {}) {
  const headers = Object.assign({}, opts.headers);
  if (TOKEN) headers['Authorization'] = 'Bearer ' + TOKEN;
  if (NODE) headers['X-SIL-Node'] = NODE;
  const r = await fetch(path, Object.assign({}, opts, { headers }));
  if (r.status === 401) { showGate(); throw new Error('требуется токен'); }
  if (r.status === 204) return null;
  let j = null;
  try { j = await r.json(); } catch (e) { /* пустое тело */ }
  if (!r.ok) throw new Error((j && j.error) || ('HTTP ' + r.status));
  return j;
}