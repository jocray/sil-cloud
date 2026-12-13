/* SIL Cloud — переключатель устройств кластера, сводка ресурсов и модалка
   «Интеграции и узлы». Использует утилиты app.js ($, h, api, toast, selectNode). */
'use strict';

let SUM = null;        // последняя сводка /api/cluster
let SET = null;        // маскированные настройки локального демона
let stBusy = false;

const KIND_LABELS = {
  crash: 'Авария (crash)',
  oom: 'Превышение RAM (oom)',
  restart: 'Авто-перезапуск',
  error: 'Ошибки',
  node_offline: 'Узел офлайн',
  node_online: 'Узел онлайн',
  stop: 'Остановка',
  throttle: 'Троттлинг CPU',
};

/* ---------- сводка и пилюли устройств ---------- */
function nodeMeta(st) {
  if (!st || !st.host) return 'проверка…';
  const free = st.host.ram_available_mb ? st.host.ram_available_mb + ' МБ своб.' : 'RAM н/д';
  return st.host.arch + ' · ' + free + ' · ' + st.running + '/' + st.locations + ' лок.';
}

function nodePill(id, title, online, meta) {
  return h('button', {
    class: 'node-pill' + (id === NODE ? ' active' : '') + (online ? '' : ' offline'),
    title: meta, onclick: () => selectNode(id),
  },
    h('i', { class: 'node-dot ' + (online ? 'on' : 'off') }),
    h('span', { class: 'node-name', text: title }),
    h('span', { class: 'node-meta', text: meta }));
}

function renderNodes() {
  const bar = $('#nodesBar');
  if (!bar) return;
  const nodes = (SUM && SUM.nodes) || [];
  const kids = [nodePill('', 'Локальный хост', true, nodeMeta(SUM && SUM.local))];
  for (const n of nodes) {
    kids.push(nodePill(n.id, '📡 ' + n.name, !!n.online,
      n.online ? nodeMeta(n.status) : ('офлайн · ' + (n.error || 'нет связи'))));
  }
  kids.push(h('button', { class: 'btn btn-small node-action', onclick: () => openSettings('nodes', true), text: 'Узел' }));
  kids.push(h('button', { class: 'btn btn-small node-action', onclick: () => openSettings('nodes', false), text: 'Настройки' }));
  bar.replaceChildren(...kids);
  renderClusterPanel(nodes);
}

function gb(mb) { return (mb / 1024).toFixed(1); }

function renderClusterPanel(nodes) {
  const p = $('#clusterPanel');
  if (!p) return;
  if (!SUM || !nodes.length) { p.classList.add('hidden'); return; }
  p.classList.remove('hidden');
  const t = SUM.totals;
  $('#clText').textContent = t.online + '/' + t.nodes + ' устройств онлайн · ' +
    t.running + '/' + t.locations + ' локаций работает';
  const ramTotal = t.ram_total_mb || 0;
  $('#clRamAlloc').style.width = (ramTotal ? Math.min(100, t.ram_allocated_mb / ramTotal * 100) : 0) + '%';
  $('#clRamUsed').style.width = (ramTotal ? Math.min(100, t.ram_used_mb / ramTotal * 100) : 0) + '%';
  $('#clRamText').textContent = ramTotal
    ? gb(t.ram_used_mb) + ' / ' + gb(ramTotal) + ' ГБ · ' + t.ram_allocated_mb + ' МБ зарезервировано'
    : 'метрики RAM недоступны';
  $('#clCpuAlloc').style.width = (t.cpu_total ? Math.min(100, t.cpu_allocated / t.cpu_total * 100) : 0) + '%';
  $('#clCpuUsed').style.width = (t.cpu_total ? Math.min(100, t.cpu_used / t.cpu_total * 100) : 0) + '%';
  $('#clCpuText').textContent = t.cpu_used.toFixed(2) + ' / ' + t.cpu_total + ' ядер · квоты ' +
    t.cpu_allocated.toFixed(2);
}

/* ---------- модалка настроек ---------- */
function switchTab(name) {
  const nodesTab = name === 'nodes';
  $('#tabNodes').classList.toggle('hidden', !nodesTab);
  $('#tabIntegrations').classList.toggle('hidden', nodesTab);
  $('#tabBtnNodes').classList.toggle('active', nodesTab);
  $('#tabBtnInt').classList.toggle('active', !nodesTab);
}

function nodeRow(n) {
  const row = h('div', { class: 'node-row' },
    h('input', { type: 'text', placeholder: 'Название', value: n.name || '' }),
    h('input', { type: 'text', placeholder: 'http://192.168.1.50:8080', value: n.url || '' }),
    h('input', { type: 'password', autocomplete: 'off', value: '', placeholder: n.has_token ? 'токен сохранён' : 'токен (если есть)' }),
    h('button', { class: 'icon-btn', title: 'Проверить связь', text: '📶', onclick: () => testNode(row) }),
    h('button', {
      class: 'icon-btn danger', title: 'Удалить узел', text: '🗑',
      onclick: () => { row.remove(); },
    }));
  row.dataset.id = n.id || '';
  return row;
}

function renderNodeRows() {
  const box = $('#nodeRows');
  box.replaceChildren();
  const nodes = (SET && SET.nodes) || [];
  for (const n of nodes) box.append(nodeRow(n));
  if (!nodes.length) box.append(nodeRow({}));
}

function renderKinds() {
  const box = $('#tgKinds');
  box.replaceChildren();
  const kinds = (SET && SET.kinds) || Object.keys(KIND_LABELS);
  const active = (SET && SET.telegram && SET.telegram.notify_events) || [];
  for (const k of kinds) {
    const cb = h('input', { type: 'checkbox', value: k });
    cb.checked = active.includes(k);
    box.append(h('label', { class: 'check-row kind-row' }, cb, KIND_LABELS[k] || k));
  }
}

function fillSettings() {
  const tg = (SET && SET.telegram) || {};
  const wh = (SET && SET.webhook) || {};
  $('#tgEnabled').checked = !!tg.enabled;
  $('#tgToken').value = '';
  $('#tgToken').placeholder = tg.has_bot_token ? 'токен сохранён — введите новый для замены' : '123456789:AA…';
  $('#tgClear').checked = false;
  $('#tgChat').value = tg.chat_id || '';
  $('#whEnabled').checked = !!wh.enabled;
  $('#whUrl').value = wh.url || '';
  renderNodeRows();
  renderKinds();
}

async function openSettings(tab, addRow) {
  $('#stErr').textContent = '';
  try {
    SET = await api('/api/settings');
  } catch (e) {
    toast(e.message, true);
    return;
  }
  fillSettings();
  if (addRow) $('#nodeRows').append(nodeRow({}));
  switchTab(tab || 'nodes');
  $('#settingsDlg').showModal();
}

function collectNodes() {
  const out = [];
  for (const row of $('#nodeRows').children) {
    const ins = row.querySelectorAll('input');
    const name = ins[0].value.trim();
    const url = ins[1].value.trim();
    const token = ins[2].value.trim();
    if (!name && !url) continue;
    out.push({ id: row.dataset.id || '', name, url, token });
  }
  return out;
}

async function saveSettings(silent) {
  const kinds = [];
  for (const cb of $('#tgKinds').querySelectorAll('input')) if (cb.checked) kinds.push(cb.value);
  const tg = {
    enabled: $('#tgEnabled').checked,
    chat_id: parseInt($('#tgChat').value || '0', 10),
    notify_events: kinds,
  };
  const tok = $('#tgToken').value.trim();
  if (tok) tg.bot_token = tok;
  if ($('#tgClear').checked) tg.clear_bot_token = true;
  const body = {
    nodes: collectNodes(),
    telegram: tg,
    webhook: { enabled: $('#whEnabled').checked, url: $('#whUrl').value.trim() },
  };
  SET = await api('/api/settings', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  fillSettings();
  if (!silent) toast('Настройки сохранены');
  await refresh();
  return SET;
}

async function onSaveSettings() {
  if (stBusy) return;
  stBusy = true;
  $('#stErr').textContent = '';
  try {
    await saveSettings(false);
    $('#settingsDlg').close();
  } catch (e) {
    $('#stErr').textContent = e.message;
  } finally { stBusy = false; }
}

async function testNode(row) {
  const ins = row.querySelectorAll('input');
  const body = {
    id: row.dataset.id || '',
    name: ins[0].value.trim(),
    url: ins[1].value.trim(),
    token: ins[2].value.trim(),
  };
  if (!body.url && !body.id) { toast('Укажите URL устройства', true); return; }
  toast('Проверяю связь…');
  try {
    const j = await api('/api/nodes/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const st = j.status;
    toast('На связи: ' + st.host.hostname + ' · ' + st.host.os + '/' + st.host.arch +
      ' · ' + st.running + '/' + st.locations + ' локаций');
  } catch (e) { toast('Нет связи: ' + e.message, true); }
}

async function onTestNotify() {
  if (stBusy) return;
  stBusy = true;
  $('#stErr').textContent = '';
  try {
    await saveSettings(true);           // тестируем то, что сейчас на экране
    const res = await api('/api/settings/test-notify', { method: 'POST' });
    toast('Telegram: ' + res.telegram + ' · Webhook: ' + res.webhook,
      String(res.telegram).startsWith('ошибка') || String(res.webhook).startsWith('ошибка'));
  } catch (e) {
    $('#stErr').textContent = e.message;
  } finally { stBusy = false; }
}

/* ---------- инициализация ---------- */
function initCluster() {
  document.addEventListener('sil:state', (e) => {
    SUM = e.detail.cluster;
    renderNodes();
  });
  $('#tabBtnNodes').addEventListener('click', () => switchTab('nodes'));
  $('#tabBtnInt').addEventListener('click', () => switchTab('integrations'));
  $('#addNodeBtn').addEventListener('click', () => $('#nodeRows').append(nodeRow({})));
  $('#stSave').addEventListener('click', onSaveSettings);
  $('#stTest').addEventListener('click', onTestNotify);
  $('#stCancel').addEventListener('click', () => $('#settingsDlg').close());
  $('#stClose').addEventListener('click', () => $('#settingsDlg').close());
  renderNodes();
}

initCluster();