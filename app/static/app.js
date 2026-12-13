/* SIL Cloud — консоль JOCRAY Lab. Модуль 3/3: состояние и дашборд.
 * Владеет состоянием кластера/локаций, опросом /api/*, карточками,
 * событиями, экраном токена и шиной sil:state. Vanilla JS, без CDN.
 * Утилиты — utils.js, модальные окна — dialogs.js, кластер — cluster.js. */
'use strict';

let STATUS = null;
let LOCS = [];
let CLUSTER = null;
let evCursor = 0;
let lastCardsKey = '';

/* ---------- переключение устройства ---------- */
function selectNode(id) {
  const next = id || '';
  if (next === NODE) return;
  NODE = next;
  if (NODE) localStorage.setItem('sil_node', NODE);
  else localStorage.removeItem('sil_node');
  evCursor = 0;
  $('#events').replaceChildren();
  lastCardsKey = '';
  closeLogs();
  for (const sel of ['#logsDlg', '#filesDlg', '#editDlg']) {
    const d = $(sel);
    if (d && d.open) d.close();
  }
  refresh();
}

/* ---------- опрос состояния ---------- */
async function refresh() {
  try {
    const [st, locs, ev, cl] = await Promise.all([
      api('/api/status'),
      api('/api/locations'),
      api('/api/events?after=' + evCursor),
      api('/api/cluster'),   // всегда локальный агрегат, независимо от NODE
    ]);
    STATUS = st;
    LOCS = locs || [];
    CLUSTER = cl;
    // Выбранный узел исчез из настроек кластера — возвращаемся на локальный хост.
    if (NODE !== '') {
      const nodes = (CLUSTER && CLUSTER.nodes) || [];
      if (!nodes.some((n) => n.id === NODE)) {
        selectNode('');
        return;
      }
    }
    renderStatus();
    renderCards();
    appendEvents((ev && ev.events) || []);
    $('#gate').classList.add('hidden');
    document.dispatchEvent(new CustomEvent('sil:state', {
      detail: { cluster: CLUSTER, node: NODE, status: STATUS },
    }));
  } catch (e) {
    if (e.message !== 'требуется токен') {
      $('#hostChip').textContent = 'демон недоступен';
    }
  }
}

function currentNodeName() {
  if (!NODE) return '';
  const n = ((CLUSTER && CLUSTER.nodes) || []).find(x => x.id === NODE);
  return n ? n.name : NODE;
}

function renderStatus() {
  const st = STATUS, host = st.host, al = st.alloc;
  const ndName = currentNodeName();
  $('#hostChip').textContent = (ndName ? ndName + ' · ' : '') +
    host.hostname + ' · ' + host.arch + ' · ' + host.cpus + ' CPU';
  $('#hostTitle').textContent = ndName ? 'Устройство: ' + ndName : 'Хост-устройство';
  $('#hostMeta').textContent =
    host.os + '/' + host.arch + ' · ядро ' + host.kernel + ' · ' + host.cpu_model +
    ' · аптайм ' + fmtDur(host.uptime_sec) + (host.termux ? ' · Termux' : '');
  $('#ver').textContent = 'SIL Cloud ' + st.version + ' · демон ' + fmtDur(st.daemon_uptime_sec) +
    ' · ' + st.running + '/' + st.locations + ' локаций работает' +
    (ndName ? ' · узел: ' + ndName : '');
  $('#logoutBtn').classList.toggle('hidden', !st.token_required);
  if (al.ram_total_mb > 0) {
    const allocPct = Math.min(100, al.ram_allocated_mb / al.ram_total_mb * 100);
    const usedPct = Math.min(100, al.ram_used_mb / al.ram_total_mb * 100);
    $('#ramAlloc').style.width = allocPct + '%';
    $('#ramUsed').style.width = usedPct + '%';
    $('#ramText').textContent = al.ram_allocated_mb + ' / ' + al.ram_total_mb + ' МБ зарезервировано · ' +
      al.ram_used_mb + ' МБ используется (свободно ' + host.ram_available_mb + ' МБ)';
  } else {
    $('#ramText').textContent = 'метрики RAM недоступны на этом хосте';
    $('#ramAlloc').style.width = '0%';
    $('#ramUsed').style.width = '0%';
  }
  $('#ramWarn').classList.toggle('hidden', !al.overcommit_ram);
  $('#ramAlloc').parentElement.classList.toggle('over', al.overcommit_ram);
  if (al.cpu_total > 0) {
    $('#cpuAlloc').style.width = Math.min(100, al.cpu_allocated / al.cpu_total * 100) + '%';
    $('#cpuUsed').style.width = Math.min(100, al.cpu_used / al.cpu_total * 100) + '%';
    $('#cpuText').textContent = al.cpu_allocated.toFixed(2) + ' / ' + al.cpu_total + ' ядер зарезервировано · ' +
      al.cpu_used.toFixed(2) + ' используется';
  } else {
    $('#cpuText').textContent = '—';
  }
  $('#cpuWarn').classList.toggle('hidden', !al.overcommit_cpu);
  $('#cpuAlloc').parentElement.classList.toggle('over', al.overcommit_cpu);
}

/* ---------- карточки ---------- */
function renderCards() {
  const q = $('#search').value.trim().toLowerCase();
  const key = NODE + '|' + JSON.stringify(LOCS) + '|' + q;
  if (key === lastCardsKey) return;
  lastCardsKey = key;
  const wrap = $('#cards');
  wrap.replaceChildren();
  const shown = LOCS.filter(l => !q || l.name.toLowerCase().includes(q) || l.slug.includes(q));
  $('#empty').classList.toggle('hidden', LOCS.length > 0);
  for (const l of shown) wrap.append(buildCard(l));
}

function metricCell(label, value, unit, sub, mono) {
  return h('div', { class: 'metric' + (mono ? ' metric-mono' : '') },
    h('span', { class: 'metric-label', text: label }),
    h('div', { class: 'metric-value' },
      h('b', { text: value }),
      unit ? h('span', { class: 'unit', text: unit }) : null),
    sub ? h('div', { class: 'metric-sub', text: sub }) : null);
}

function buildCard(l) {
  const running = l.state === 'running';
  const busy = l.state === 'stopping';
  const ramLimit = l.max_ram_mb > 0 ? l.max_ram_mb : 0;
  const ramPct = ramLimit > 0 ? Math.min(100, l.ram_bytes / (ramLimit * 1048576) * 100) : 0;
  const ramFill = h('div', { class: 'used' });
  ramFill.style.width = ramPct + '%';
  const ramMeter = h('div', { class: 'meter card-meter' }, ramFill);
  if (ramLimit > 0 && ramPct > 90) ramMeter.classList.add('over');
  const badge = h('span', { class: 'status-badge status-' + l.state },
    h('i', { class: 'status-dot' }),
    h('span', { text: STATE_RU[l.state] || l.state }));
  const portVal = running && l.runtime_port ? String(l.runtime_port) : (l.port ? String(l.port) : 'авто');
  const portSub = running && l.runtime_port ? 'прокси активен' : (l.port ? 'при старте' : 'подберётся сам');
  const openBtn = h('a', {
    class: 'icon-btn', href: withNode(l.url), target: '_blank', rel: 'noopener',
    title: 'Открыть приложение (прокси)', text: '↗',
  });
  if (!running) openBtn.style.display = 'none';
  const mainBtn = running || busy
    ? h('button', {
      class: 'btn', disabled: busy ? '' : null,
      onclick: () => doAction(l.slug, 'stop'),
      text: busy ? 'Остановка…' : '■ Стоп',
    })
    : h('button', { class: 'btn btn-primary', onclick: () => doAction(l.slug, 'start'), text: '▶ Старт' });
  const restartBtn = h('button', {
    class: 'icon-btn', title: 'Перезапустить', disabled: busy ? '' : null,
    onclick: () => doAction(l.slug, 'restart'), text: '↻',
  });
  const tools = h('div', { class: 'card-tools' },
    h('button', { class: 'icon-btn', title: 'Логи', text: '≡', onclick: () => openLogs(l.slug, l.name) }),
    h('button', { class: 'icon-btn', title: 'Файлы', text: '🗀', onclick: () => openFiles(l.slug, l.name) }),
    h('button', { class: 'icon-btn', title: 'Настройки', text: '✎', onclick: () => openEdit(l) }),
    h('button', { class: 'icon-btn', title: 'Экспорт .zip', text: '⬇', onclick: () => exportLoc(l.slug) }),
    h('button', { class: 'icon-btn danger', title: 'Удалить', text: '🗑', onclick: () => deleteLoc(l) }));
  return h('div', { class: 'card' },
    h('div', { class: 'card-top' },
      h('h3', { text: l.name }),
      h('span', { class: 'slug', text: l.slug })),
    h('div', { class: 'card-sub' },
      badge,
      h('div', { class: 'cmd', title: l.command || 'команда не задана', text: l.command || '— команда не задана —' })),
    h('div', { class: 'metrics' },
      metricCell('RAM', fmtMB(l.ram_bytes), 'МБ', ramLimit ? 'лимит ' + ramLimit + ' МБ' : 'без лимита'),
      metricCell('CPU', l.cpu.toFixed(2), '', l.max_cpu > 0 ? 'лимит ' + l.max_cpu.toFixed(2) + ' ядра' : 'без лимита'),
      metricCell('Порт', portVal, '', portSub, true),
      metricCell('Аптайм', fmtDur(l.uptime_sec), '', 'процессов ' + l.procs + ' · рестартов ' + l.restarts)),
    ramMeter,
    l.last_error ? h('div', { class: 'card-err', text: l.last_error }) : null,
    h('div', { class: 'card-actions' }, mainBtn, restartBtn, openBtn),
    tools);
}

async function doAction(slug, action) {
  try {
    await api('/api/locations/' + slug + '/' + action, { method: 'POST' });
    lastCardsKey = '';
    await refresh();
  } catch (e) { toast(e.message, true); }
}

async function deleteLoc(l) {
  if (!confirm('Удалить локацию «' + l.name + '» вместе со всеми файлами и логами?')) return;
  try {
    await api('/api/locations/' + l.slug, { method: 'DELETE' });
    toast('Локация ' + l.slug + ' удалена');
    lastCardsKey = '';
    await refresh();
  } catch (e) { toast(e.message, true); }
}

function exportLoc(slug) {
  let url = '/api/locations/' + slug + '/export';
  if (TOKEN) url += '?token=' + encodeURIComponent(TOKEN);
  window.location.href = withNode(url);
}

/* ---------- события ---------- */
function appendEvents(events) {
  const box = $('#events');
  for (const ev of events) {
    evCursor = Math.max(evCursor, ev.seq);
    box.append(h('div', { class: 'event' },
      h('span', { class: 't', text: fmtTime(ev.time) }),
      h('span', { class: 'k k-' + ev.kind, text: ev.kind }),
      h('span', { class: 'm', text: (ev.slug ? '[' + ev.slug + '] ' : '') + ev.message })));
  }
  while (box.children.length > 100) box.firstChild.remove();
  if (events.length) box.scrollTop = box.scrollHeight;
}

/* ---------- импорт / демо ---------- */
async function importSnapshot(file) {
  const fd = new FormData();
  fd.append('snapshot', file);
  try {
    const v = await api('/api/import', { method: 'POST', body: fd });
    toast('Импортирована локация ' + v.slug + ' (автозапуск выключен)');
    lastCardsKey = '';
    await refresh();
  } catch (e) { toast(e.message, true); }
}

async function createDemo() {
  try {
    const v = await api('/api/demo', { method: 'POST' });
    toast('Демо-локация ' + v.slug + ': ' + (STATE_RU[v.state] || v.state));
    lastCardsKey = '';
    await refresh();
  } catch (e) { toast(e.message, true); }
}

/* ---------- токен ---------- */
function showGate() {
  $('#gate').classList.remove('hidden');
  $('#gateInput').focus();
}

async function gateLogin() {
  const prev = TOKEN;
  TOKEN = $('#gateInput').value.trim();
  try {
    await api('/api/status');
    localStorage.setItem('sil_token', TOKEN);
    $('#gate').classList.add('hidden');
    $('#gateErr').textContent = '';
    $('#gateInput').value = '';
    await refresh();
  } catch (e) {
    TOKEN = prev;
    $('#gateErr').textContent = 'Токен не подошёл. Проверьте флаг --token / SIL_TOKEN у демона.';
  }
}

function logout() {
  TOKEN = '';
  localStorage.removeItem('sil_token');
  document.cookie = 'sil_token=; Max-Age=0; path=/';
  location.reload();
}

/* ---------- инициализация ---------- */
function init() {
  // Тема фиксированная (чёрно-белая); старую настройку темы убираем из хранилища.
  localStorage.removeItem('sil_theme');
  $('#logoutBtn').addEventListener('click', logout);
  $('#gateBtn').addEventListener('click', gateLogin);
  $('#gateInput').addEventListener('keydown', (e) => { if (e.key === 'Enter') gateLogin(); });
  $('#newBtn').addEventListener('click', () => openEdit(null));
  $('#demoBtn').addEventListener('click', createDemo);
  $('#importBtn').addEventListener('click', () => $('#importFile').click());
  $('#importFile').addEventListener('change', (e) => {
    if (e.target.files[0]) importSnapshot(e.target.files[0]);
    e.target.value = '';
  });
  $('#search').addEventListener('input', renderCards);
  initDialogs();
  document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh(); });
  refresh();
  setInterval(() => { if (!document.hidden) refresh(); }, 2000);
}

init();