/* SIL Cloud — консоль JOCRAY Lab. Модуль 2/3: модальные окна.
 * Редактор локации, живые логи и файловый менеджер.
 * Использует утилиты utils.js; refresh/currentNodeName определены в app.js
 * и вызываются только во время работы (после загрузки всех скриптов). */
'use strict';

let logsState = null;   // { slug, after, timer }
let filesSlug = null;
let editSlug = null;    // null = создание

/* ---------- редактор локации ---------- */
function envRow(k, v) {
  const row = h('div', { class: 'env-row' },
    h('input', { type: 'text', placeholder: 'KEY', value: k || '' }),
    h('input', { type: 'text', placeholder: 'value', value: v || '' }),
    h('button', { class: 'icon-btn danger', title: 'Убрать', text: '✕', onclick: () => row.remove() }));
  return row;
}

function openEdit(l) {
  editSlug = l ? l.slug : null;
  $('#edTitle').textContent = l ? 'Настройки: ' + l.name : 'Новая локация';
  $('#edSlugField').classList.toggle('hidden', !!l);
  $('#edName').value = l ? l.name : '';
  $('#edSlug').value = '';
  $('#edCommand').value = l ? l.command : '';
  $('#edRam').value = l ? l.max_ram_mb : 256;
  $('#edCpu').value = l ? l.max_cpu : 1;
  $('#edPort').value = l ? l.port : 0;
  $('#edEnforce').checked = l ? l.enforce_limits : true;
  $('#edAutoStart').checked = l ? l.auto_start : false;
  $('#edAutoRestart').checked = l ? l.auto_restart : true;
  const rows = $('#envRows');
  rows.replaceChildren();
  const env = (l && l.env) || {};
  for (const [k, v] of Object.entries(env)) rows.append(envRow(k, v));
  $('#edHint').textContent = l && l.state === 'running'
    ? 'Локация работает: лимиты применятся сразу, команда/ENV/порт — после перезапуска.'
    : 'Системные переменные SIL_LOCATION_NAME, SIL_LOCATION_SLUG, SIL_PORT, SIL_MAX_RAM_MB, SIL_MAX_CPU задаются автоматически.';
  $('#edErr').textContent = '';
  $('#editDlg').showModal();
}

async function saveEdit() {
  const env = {};
  for (const row of $('#envRows').children) {
    const k = row.children[0].value.trim();
    if (k) env[k] = row.children[1].value;
  }
  const body = {
    name: $('#edName').value.trim(),
    command: $('#edCommand').value.trim(),
    max_ram_mb: parseInt($('#edRam').value || '0', 10),
    max_cpu: parseFloat($('#edCpu').value || '0'),
    port: parseInt($('#edPort').value || '0', 10),
    enforce_limits: $('#edEnforce').checked,
    auto_start: $('#edAutoStart').checked,
    auto_restart: $('#edAutoRestart').checked,
    env,
  };
  try {
    if (editSlug) {
      await api('/api/locations/' + editSlug, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      toast('Сохранено. Команда/ENV/порт — после перезапуска.');
    } else {
      const slug = $('#edSlug').value.trim();
      if (slug) body.slug = slug;
      const v = await api('/api/locations', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      toast('Локация ' + v.slug + ' создана');
    }
    $('#editDlg').close();
    lastCardsKey = '';
    await refresh();
  } catch (e) { $('#edErr').textContent = e.message; }
}

/* ---------- логи ---------- */
function logLineEl(l) {
  return h('div', { class: 'log-line' + (l.text.startsWith('[sil]') ? ' sil' : '') },
    h('span', { class: 't', text: fmtTime(l.time) }),
    h('span', { class: 'x', text: l.text }));
}

async function openLogs(slug, name) {
  $('#lgTitle').textContent = 'Логи: ' + name + (NODE ? ' · ' + currentNodeName() : '');
  $('#lgBody').replaceChildren();
  $('#logsDlg').showModal();
  try {
    const j = await api('/api/locations/' + slug + '/logs?tail=300');
    for (const l of j.lines || []) $('#lgBody').append(logLineEl(l));
    logsState = { slug, after: j.last_seq, timer: setInterval(pollLogs, 1200) };
    const wrap = $('#lgWrap');
    wrap.scrollTop = wrap.scrollHeight;
  } catch (e) { toast(e.message, true); }
}

async function pollLogs() {
  if (!logsState) return;
  try {
    const j = await api('/api/locations/' + logsState.slug + '/logs?after=' + logsState.after + '&tail=1000');
    logsState.after = Math.max(logsState.after, j.last_seq);
    if (!(j.lines || []).length) return;
    const wrap = $('#lgWrap'), body = $('#lgBody');
    const stick = wrap.scrollTop + wrap.clientHeight >= wrap.scrollHeight - 40;
    for (const l of j.lines) body.append(logLineEl(l));
    while (body.children.length > 3000) body.firstChild.remove();
    if (stick) wrap.scrollTop = wrap.scrollHeight;
  } catch (e) { /* демон мог уйти в перезапуск — молча ждём */ }
}

function closeLogs() {
  if (logsState) { clearInterval(logsState.timer); logsState = null; }
}

/* ---------- файлы ---------- */
async function openFiles(slug, name) {
  filesSlug = slug;
  $('#flTitle').textContent = 'Файлы: ' + name + (NODE ? ' · ' + currentNodeName() : '');
  $('#flErr').textContent = '';
  $('#filesDlg').showModal();
  await reloadFiles();
}

async function reloadFiles() {
  if (!filesSlug) return;
  try {
    const j = await api('/api/locations/' + filesSlug + '/files');
    const body = $('#flBody');
    body.replaceChildren();
    const files = j.files || [];
    $('#flEmpty').classList.toggle('hidden', files.length > 0);
    for (const f of files) {
      const exec = h('input', { type: 'checkbox', class: 'exec-check', title: 'chmod +x' });
      exec.checked = f.exec;
      exec.addEventListener('change', async () => {
        try {
          await api('/api/locations/' + filesSlug + '/files/' + encPath(f.path), {
            method: 'PATCH',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ exec: exec.checked }),
          });
        } catch (e) { toast(e.message, true); exec.checked = !exec.checked; }
      });
      let dl = '/api/locations/' + filesSlug + '/files/' + encPath(f.path);
      if (TOKEN) dl += '?token=' + encodeURIComponent(TOKEN);
      dl = withNode(dl);
      body.append(h('tr', {},
        h('td', { class: 'file-path', text: f.path }),
        h('td', { class: 'file-size', text: fmtSize(f.size) }),
        h('td', {}, exec),
        h('td', {}, h('div', { class: 'file-ops' },
          h('a', { class: 'icon-btn', href: dl, title: 'Скачать', text: '⬇' }),
          h('button', {
            class: 'icon-btn danger', title: 'Удалить', text: '🗑',
            onclick: async () => {
              if (!confirm('Удалить файл ' + f.path + '?')) return;
              try {
                await api('/api/locations/' + filesSlug + '/files/' + encPath(f.path), { method: 'DELETE' });
                await reloadFiles();
              } catch (e) { toast(e.message, true); }
            },
          })))));
    }
  } catch (e) { $('#flErr').textContent = e.message; }
}

async function uploadFiles(fileList) {
  if (!filesSlug || !fileList.length) return;
  for (const f of fileList) {
    const fd = new FormData();
    fd.append('file', f);
    fd.append('path', f.name);
    try {
      await api('/api/locations/' + filesSlug + '/files', { method: 'POST', body: fd });
    } catch (e) { toast(f.name + ': ' + e.message, true); }
  }
  toast('Загрузка завершена');
  await reloadFiles();
}

/* ---------- привязка событий модальных окон ---------- */
function initDialogs() {
  $('#edSave').addEventListener('click', saveEdit);
  $('#edCancel').addEventListener('click', () => $('#editDlg').close());
  $('#edClose').addEventListener('click', () => $('#editDlg').close());
  $('#addEnvBtn').addEventListener('click', () => $('#envRows').append(envRow('', '')));
  $('#lgClose').addEventListener('click', () => $('#logsDlg').close());
  $('#logsDlg').addEventListener('close', closeLogs);
  $('#flClose').addEventListener('click', () => $('#filesDlg').close());
  $('#filesDlg').addEventListener('close', () => { filesSlug = null; });
  $('#flUpload').addEventListener('change', (e) => {
    uploadFiles(Array.from(e.target.files));
    e.target.value = '';
  });
  for (const dlg of document.querySelectorAll('dialog')) {
    dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
  }
}