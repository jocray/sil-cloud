'use strict';

let SUM = null;
let SET = null;
let stBusy = false;

function nodeMeta(st) {
	if (!st || !st.host) return t('nodeChecking');
	const free = st.host.ram_available_mb ? tf('nodeFreeMb', st.host.ram_available_mb) : t('nodeRamNa');
	return tf('nodeMeta', st.host.arch, free, st.running, st.locations);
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
	const kids = [nodePill('', t('nodeLocal'), true, nodeMeta(SUM && SUM.local))];
	for (const n of nodes) {
		kids.push(nodePill(n.id, '📡 ' + n.name, !!n.online,
			n.online ? nodeMeta(n.status) : tf('nodeOffline', n.error || t('nodeNoLink'))));
	}
	kids.push(h('button', { class: 'btn btn-small node-action', onclick: () => openSettings('nodes', true), text: t('nodeBtn') }));
	kids.push(h('button', { class: 'btn btn-small node-action', onclick: () => openSettings('nodes', false), text: t('settingsBtn') }));
	bar.replaceChildren(...kids);
	renderClusterPanel(nodes);
}

function gb(mb) { return (mb / 1024).toFixed(1); }

function renderClusterPanel(nodes) {
	const p = $('#clusterPanel');
	if (!p) return;
	if (!SUM || !nodes.length) { p.classList.add('hidden'); return; }
	p.classList.remove('hidden');
	const tt = SUM.totals;
	$('#clText').textContent = tf('clusterText', tt.online, tt.nodes, tt.running, tt.locations);
	const ramTotal = tt.ram_total_mb || 0;
	$('#clRamAlloc').style.width = (ramTotal ? Math.min(100, tt.ram_allocated_mb / ramTotal * 100) : 0) + '%';
	$('#clRamUsed').style.width = (ramTotal ? Math.min(100, tt.ram_used_mb / ramTotal * 100) : 0) + '%';
	$('#clRamText').textContent = ramTotal
		? tf('clusterRamText', gb(tt.ram_used_mb), gb(ramTotal), tt.ram_allocated_mb)
		: t('clusterRamNa');
	$('#clCpuAlloc').style.width = (tt.cpu_total ? Math.min(100, tt.cpu_allocated / tt.cpu_total * 100) : 0) + '%';
	$('#clCpuUsed').style.width = (tt.cpu_total ? Math.min(100, tt.cpu_used / tt.cpu_total * 100) : 0) + '%';
	$('#clCpuText').textContent = tf('clusterCpuText', tt.cpu_used.toFixed(2), tt.cpu_total, tt.cpu_allocated.toFixed(2));
}

function switchTab(name) {
	const nodesTab = name === 'nodes';
	$('#tabNodes').classList.toggle('hidden', !nodesTab);
	$('#tabIntegrations').classList.toggle('hidden', nodesTab);
	$('#tabBtnNodes').classList.toggle('active', nodesTab);
	$('#tabBtnInt').classList.toggle('active', !nodesTab);
}

function nodeRow(n) {
	const row = h('div', { class: 'node-row' },
		h('input', { type: 'text', placeholder: t('nodeNamePh'), value: n.name || '' }),
		h('input', { type: 'text', placeholder: 'http://192.168.1.50:8080', value: n.url || '' }),
		h('input', { type: 'password', autocomplete: 'off', value: '', placeholder: n.has_token ? t('nodeTokenSaved') : t('nodeTokenPh') }),
		h('button', { class: 'icon-btn', title: t('nodeTestT'), text: '📶', onclick: () => testNode(row) }),
		h('button', {
			class: 'icon-btn danger', title: t('nodeRemoveT'), text: '🗑',
			onclick: () => { row.remove(); },
		}));
	row.dataset.id = n.id || '';
	row.dataset.hasToken = n.has_token ? '1' : '';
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
	const kinds = (SET && SET.kinds) || ['crash', 'oom', 'restart', 'error', 'node_offline', 'node_online', 'stop', 'throttle'];
	const active = (SET && SET.telegram && SET.telegram.notify_events) || [];
	for (const k of kinds) {
		const cb = h('input', { type: 'checkbox', value: k });
		cb.checked = active.includes(k);
		box.append(h('label', { class: 'check-row kind-row' }, cb, kindLabel(k)));
	}
}

function fillSettings() {
	const tg = (SET && SET.telegram) || {};
	const wh = (SET && SET.webhook) || {};
	$('#tgEnabled').checked = !!tg.enabled;
	$('#tgToken').value = '';
	$('#tgToken').placeholder = tg.has_bot_token ? t('tgTokenSavedPh') : '123456789:AA…';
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
	if (!silent) toast(t('toastSettings'));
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
	if (!body.url && !body.id) { toast(t('toastNeedUrl'), true); return; }
	toast(t('toastChecking'));
	try {
		const j = await api('/api/nodes/test', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(body),
		});
		const st = j.status;
		toast(tf('toastNodeOk', st.host.hostname, st.host.os, st.host.arch, st.running, st.locations));
	} catch (e) { toast(tf('toastNodeFail', e.message), true); }
}

async function onTestNotify() {
	if (stBusy) return;
	stBusy = true;
	$('#stErr').textContent = '';
	try {
		await saveSettings(true);
		const res = await api('/api/settings/test-notify', { method: 'POST' });
		toast(tf('toastTest', res.telegram, res.webhook),
			String(res.telegram).startsWith('ошибка') || String(res.webhook).startsWith('ошибка'));
	} catch (e) {
		$('#stErr').textContent = e.message;
	} finally { stBusy = false; }
}

function retranslateSettings() {
	const dlg = $('#settingsDlg');
	if (!dlg || !dlg.open) return;
	for (const row of $('#nodeRows').children) {
		const ins = row.querySelectorAll('input');
		if (ins.length < 3) continue;
		ins[0].placeholder = t('nodeNamePh');
		ins[2].placeholder = row.dataset.hasToken === '1' ? t('nodeTokenSaved') : t('nodeTokenPh');
		const btns = row.querySelectorAll('button');
		if (btns[0]) btns[0].title = t('nodeTestT');
		if (btns[1]) btns[1].title = t('nodeRemoveT');
	}
	const tg = (SET && SET.telegram) || {};
	$('#tgToken').placeholder = tg.has_bot_token ? t('tgTokenSavedPh') : '123456789:AA…';
	for (const lbl of $('#tgKinds').children) {
		const cb = lbl.querySelector('input');
		if (cb && lbl.lastChild) lbl.lastChild.textContent = kindLabel(cb.value);
	}
}

function initCluster() {
	document.addEventListener('sil:state', (e) => {
		SUM = e.detail.cluster;
		renderNodes();
	});
	document.addEventListener('sil:lang', () => {
		renderNodes();
		retranslateSettings();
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