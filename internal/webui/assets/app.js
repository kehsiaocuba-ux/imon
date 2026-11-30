// imon window for Chromebooks and Linux. It shows what imon (running on this
// computer) computes; every change goes back to it. No framework, no
// external files.
'use strict';

const $ = (id) => document.getElementById(id);
const PAGE_SIZES = [25, 50, 100];

// h builds an element: h('button', {class: 'x', onclick: fn}, 'text', child...)
function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className = v;
    else if (k === 'value') el.value = v;
    else if (k === 'checked') el.checked = !!v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const c of children.flat()) {
    if (c === undefined || c === null || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return el;
}

// --- talking to imon ------------------------------------------------------------------

class Locked extends Error {}

async function api(path, body) {
  const opts = { headers: { 'X-Imon': '1' } };
  if (body !== undefined) {
    opts.method = 'POST';
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  let resp;
  try {
    resp = await fetch(path, opts);
  } catch (e) {
    throw new Error('imon is not running (it was stopped, or Linux was shut down). Open imon from the app launcher.');
  }
  let data = {};
  try { data = await resp.json(); } catch (e) { /* not JSON */ }
  if (resp.status === 401) throw new Locked(data.message || 'locked');
  if (!resp.ok) {
    const err = new Error(data.error || resp.statusText);
    err.confirm = !!data.confirm; // the server asks the user to confirm (then send force: true)
    throw err;
  }
  return data;
}

function download(path) {
  const a = h('a', { href: path, download: '' });
  document.body.append(a);
  a.click();
  a.remove();
}

let statusTimer = null;
let lastServerStatus = '';
function setStatus(text) {
  $('status').textContent = text;
}

function failed(e) {
  if (e instanceof Locked) { showLocked(); return; }
  alertBox('imon', e.message);
}

// --- tables and pages -------------------------------------------------------------------

// Table renders rows of cells ({text, tone}) with selectable rows.
class Table {
  constructor(el, opts = {}) {
    this.el = el;
    this.opts = opts;
    this.columns = [];
    this.rows = [];
    this.offset = 0;
    this.selected = -1; // index in all rows (offset included)
    this.empty = opts.empty || 'Nothing to show yet.';
  }
  setColumns(columns) { this.columns = columns || []; }
  // setRows shows rows (the page starting at offset of all rows).
  setRows(rows, offset = 0) {
    this.rows = rows || [];
    this.offset = offset;
    this.render();
  }
  render() {
    const head = h('tr', null, this.columns.map((c) => {
      const th = h('th', { class: c.right ? 'right' : '' }, c.title);
      th.style.minWidth = Math.round(c.width * 0.8) + 'px';
      return th;
    }));
    const body = h('tbody');
    if (this.rows.length === 0) {
      body.append(h('tr', null, h('td', { class: 'empty', colspan: String(this.columns.length || 1) }, this.empty)));
    }
    this.rows.forEach((row, i) => {
      const index = this.offset + i;
      const tr = h('tr', { class: (this.opts.selectable ? 'selectable' : '') + (index === this.selected ? ' selected' : '') },
        row.map((cell, j) => h('td', { class: ((this.columns[j] || {}).right ? 'right ' : '') + (cell.tone ? 'tone-' + cell.tone : '') }, cell.text)));
      if (this.opts.selectable) {
        tr.addEventListener('click', () => this.select(index));
        if (this.opts.onActivate) tr.addEventListener('dblclick', () => { this.select(index); this.opts.onActivate(index); });
      }
      body.append(tr);
    });
    const scroll = this.el.scrollTop;
    this.el.replaceChildren(h('table', null, h('thead', null, head), body));
    this.el.scrollTop = scroll;
  }
  select(index) {
    this.selected = index;
    for (const [i, tr] of [...this.el.querySelectorAll('tbody tr')].entries()) {
      tr.classList.toggle('selected', this.offset + i === index);
    }
    if (this.opts.onSelect) this.opts.onSelect(index);
  }
}

// Pager shows « First ‹ Previous Next › Last » and the rows per page.
class Pager {
  constructor(el, onChange) {
    this.el = el;
    this.onChange = onChange;
    this.page = 0;
    this.per = PAGE_SIZES[0];
    this.total = 0;
  }
  pages() { return Math.max(1, Math.ceil(this.total / this.per)); }
  clamp() { this.page = Math.min(Math.max(0, this.page), this.pages() - 1); }
  setTotal(total) { this.total = total; this.clamp(); this.render(); }
  go(page) { this.page = page; this.clamp(); this.render(); this.onChange(); }
  render() {
    const last = this.pages() - 1;
    const from = this.page * this.per;
    const to = Math.min(from + this.per, this.total);
    const text = this.total === 0 ? 'No rows'
      : `Page ${fmt(this.page + 1)} of ${fmt(last + 1)}  ·  rows ${fmt(from + 1)}-${fmt(to)} of ${fmt(this.total)}`;
    const per = h('select', { 'aria-label': 'Rows per page', onchange: (e) => { this.per = +e.target.value; this.page = Math.floor(from / this.per); this.clamp(); this.render(); this.onChange(); } },
      PAGE_SIZES.map((n) => h('option', { value: String(n) }, String(n))));
    per.value = String(this.per);
    this.el.replaceChildren(
      h('button', { type: 'button', disabled: this.page === 0, onclick: () => this.go(0) }, '« First'),
      h('button', { type: 'button', disabled: this.page === 0, onclick: () => this.go(this.page - 1) }, '‹ Previous'),
      h('button', { type: 'button', disabled: this.page >= last, onclick: () => this.go(this.page + 1) }, 'Next ›'),
      h('button', { type: 'button', disabled: this.page >= last, onclick: () => this.go(last) }, 'Last »'),
      h('span', { class: 'text' }, text),
      h('label', null, 'Rows per page: ', per));
  }
}

// ClientPaged shows all rows of a list page by page (lists sent whole).
class ClientPaged {
  constructor(tableEl, pagerEl, opts) {
    this.table = new Table(tableEl, opts);
    this.pager = new Pager(pagerEl, () => this.show());
    this.all = [];
  }
  set(columns, rows) {
    this.table.setColumns(columns);
    this.all = rows || [];
    this.pager.setTotal(this.all.length);
    this.show();
  }
  show() {
    const from = this.pager.page * this.pager.per;
    this.table.setRows(this.all.slice(from, from + this.pager.per), from);
  }
}

function fmt(n) { return Number(n).toLocaleString('en-US'); }

// --- dialogs -----------------------------------------------------------------------------

let modalClose = null;

// dialog shows a modal: buttons = [{text, primary, left, action}] where
// action returns true (or a promise of true) to close it.
function dialog(title, body, buttons, onClose) {
  if (modalClose) modalClose();
  document.querySelector('#modal .dialog').classList.remove('wide');
  $('modalTitle').textContent = title;
  $('modalBody').replaceChildren(...[].concat(body));
  const close = () => {
    $('modal').hidden = true;
    modalClose = null;
    document.removeEventListener('keydown', onKey);
    if (onClose) onClose();
  };
  const els = buttons.map((b) => {
    const el = h('button', { type: 'button', class: (b.primary ? 'primary ' : '') + (b.left ? 'left' : '') }, b.text);
    el.addEventListener('click', async () => {
      if (!b.action) { close(); return; }
      el.disabled = true;
      try {
        if (await b.action()) close();
      } finally {
        el.disabled = false;
      }
    });
    return el;
  });
  $('modalButtons').replaceChildren(...els);
  const onKey = (e) => {
    if (e.key === 'Escape') close();
    if (e.key === 'Enter' && e.target.tagName === 'INPUT') {
      const primary = els.find((_, i) => buttons[i].primary);
      if (primary) { e.preventDefault(); primary.click(); }
    }
  };
  document.addEventListener('keydown', onKey);
  modalClose = close;
  $('modal').hidden = false;
  const first = $('modalBody').querySelector('input, select') || els.find((_, i) => buttons[i].primary) || els[els.length - 1];
  if (first) first.focus();
  return close;
}

function alertBox(title, text) {
  return new Promise((resolve) => dialog(title, h('p', { class: 'pre' }, text), [{ text: 'OK', primary: true }], resolve));
}

// choose asks a question; it resolves with the index of the button pressed (-1: cancelled).
function choose(title, text, labels, primaryIndex = 0) {
  return new Promise((resolve) => {
    let answer = -1;
    dialog(title, [].concat(text).map((t) => (t instanceof Node ? t : h('p', null, t))),
      labels.map((l, i) => ({ text: l, primary: i === primaryIndex, action: () => { answer = i; return true; } })),
      () => resolve(answer));
  });
}

function promptBox(title, label, value) {
  return new Promise((resolve) => {
    const input = h('input', { type: 'text', value, spellcheck: 'false' });
    let answer = null;
    dialog(title, [h('p', null, label), input], [
      { text: 'OK', primary: true, action: () => { answer = input.value.trim(); return true; } },
      { text: 'Cancel' }], () => resolve(answer));
    input.select();
  });
}

function showLocked() { $('locked').hidden = false; }

// --- the state of imon -------------------------------------------------------------------

let state = null;
let periods = [];
const sites = new ClientPaged($('siteTable'), $('sitePager'), { selectable: true, empty: 'No websites yet: type an address above and click "Add website".', onActivate: () => siteAction('user', 'check') });
const refs = new ClientPaged($('refTable'), $('refPager'), { selectable: true, onActivate: () => checkSelected('reference') });
const incidents = new ClientPaged($('incidentTable'), $('incidentPager'), { empty: 'No incidents: your websites answered every check.' });
const report = new ClientPaged($('reportTable'), $('reportPager'), { selectable: true, onSelect: (i) => selectCategory(i), empty: 'Loading the report...' });
const recentTable = new Table($('recentTable'), { empty: 'No checks yet.' });
const recentPager = new Pager($('recentPager'), () => loadRecent());
const detailTable = new Table($('detailTable'), { empty: 'Select a row above to see every check of it.' });
const detailPager = new Pager($('detailPager'), () => loadDetails());

async function watch() {
  let version = null;
  for (;;) {
    try {
      const st = await api('/api/state' + (version === null ? '' : '?v=' + version));
      version = st.version;
      show(st);
    } catch (e) {
      if (e instanceof Locked) { showLocked(); return; }
      setStatus(e.message);
      await new Promise((r) => setTimeout(r, 3000));
    }
  }
}

function show(st) {
  const first = state === null;
  const before = state;
  state = st;
  if (first) setup(st);
  $('dataDir').textContent = 'Data: ' + st.app.dataDir;
  if (st.status && st.status !== lastServerStatus) {
    lastServerStatus = st.status;
    setStatus(st.status);
  }
  $('optOneCore').checked = st.settings.oneCore;
  $('optNotify').checked = st.settings.notifications;
  showAlerts(st.alerts || [], first);
  if ('autostart' in st) {
    $('optAutostartRow').hidden = false;
    $('optAutostart').checked = st.autostart;
  }
  showInterval(st.settings.interval);
  $('checkAll').disabled = !st.loaded || st.checking;
  $('checkAll').textContent = st.checking ? 'Checking...' : 'Check all now';
  $('speedTest').disabled = !st.loaded || st.speedRunning;
  $('speedTest').textContent = st.speedRunning ? 'Testing speed...' : 'Test internet speed';

  if (!st.loaded || st.loadError) {
    const banner = $('banner');
    banner.className = 'banner tone-' + (st.loadError ? 2 : 4);
    $('bannerTitle').textContent = st.loadError ? 'imon could not open its data' : 'Loading your history...';
    $('bannerDetail').textContent = st.loadError || 'This takes a few seconds with a long history.';
    return;
  }
  $('banner').className = 'banner tone-' + st.banner.tone;
  $('bannerTitle').textContent = st.banner.title;
  $('bannerDetail').textContent = st.banner.detail;
  $('speed').textContent = st.speedRunning ? 'Internet speed: measuring download, upload and ping (up to about 30 seconds)...' : st.speed;

  keepSelection(sites, before && before.sites, st.sites);
  keepSelection(refs, before && before.refs, st.refs);
  $('siteHint').textContent = st.sites.rows.length === 0
    ? 'Type the address of a website above and click "Add website" to start monitoring it.'
    : 'Select a website to check it now, change its address or how often it is checked, clear its history or remove it.';
  $('refWarn').textContent = st.refs.warn;
  incidents.set(st.incidents.columns, st.incidents.rows);
  $('incidentText').textContent = st.incidents.text;
  if (currentTab === 'recent') loadRecent();
  if (currentTab === 'reports') loadReport(true);
}

// keepSelection shows the new rows of a site list, keeping the selected site.
function keepSelection(list, old, now) {
  let url = null;
  if (old && list.table.selected >= 0) url = old.urls[list.table.selected];
  list.set(now.columns, now.rows);
  const i = url === null ? -1 : now.urls.indexOf(url);
  list.table.selected = i;
  list.show();
}

let currentTab = 'websites';

function setup(st) {
  for (const u of st.intervalUnits) $('intervalUnit').append(h('option', { value: String(u.Seconds) }, u.Name));
  periods = st.periods;
  reportPeriod.fill(periods, 'last-24h');
  recentPeriod.fill(periods, 'all');
  recentResult.setChoices(st.results, '');
}

// --- "Check every": a number and a unit ------------------------------------------------------

let shownInterval = 0;
function showInterval(seconds) {
  const n = $('intervalN');
  const unit = $('intervalUnit');
  if (seconds === shownInterval || document.activeElement === n || document.activeElement === unit) return;
  shownInterval = seconds;
  const units = [...unit.options].map((o) => +o.value).sort((a, b) => b - a);
  const u = units.find((x) => x > 1 && seconds % x === 0 && seconds >= x) || 1;
  unit.value = String(u);
  n.value = String(seconds / u);
}

async function changeInterval() {
  const n = Number($('intervalN').value);
  const seconds = n * Number($('intervalUnit').value);
  const restore = () => { const s = shownInterval; shownInterval = 0; showInterval(s); };
  if (!Number.isInteger(n) || n < 1) {
    await alertBox('Check every', 'Type a whole number (like 5), then choose seconds, minutes or hours.');
    restore();
    return;
  }
  const min = state.settings.minInterval || 10;
  if (seconds < min) {
    await alertBox('Check every', `That is too often. Checking every site takes time on this computer and network: to keep the measures reliable and the computer responsive, imon checks at most every ${min} seconds. Choose ${min} seconds or more.`);
    restore();
    return;
  }
  if (seconds === shownInterval) return;
  if (await post('/api/settings', { interval: seconds })) shownInterval = seconds; else restore();
}

// --- Period lists ----------------------------------------------------------------------------
//
// A Period list with its number ("Last ... days") and its dates ("From ... to ...").

class PeriodPicker {
  constructor(ids, onChange) {
    this.select = $(ids.select);
    this.nBox = $(ids.nBox);
    this.n = $(ids.n);
    this.unit = $(ids.unit);
    this.range = $(ids.range);
    this.from = $(ids.from);
    this.to = $(ids.to);
    this.onChange = onChange;
    this.select.addEventListener('change', () => { this.show(); this.onChange(); });
    for (const el of [this.n, this.from, this.to]) el.addEventListener('change', () => this.onChange());
  }
  fill(choices, key) {
    this.choices = choices;
    this.select.replaceChildren(...choices.map((p) => h('option', { value: p.key }, p.label)));
    this.select.value = key;
    const now = new Date();
    this.to.value = localInput(now);
    this.from.value = localInput(new Date(now.getTime() - 24 * 3600e3));
    this.show();
  }
  choice() { return (this.choices || []).find((p) => p.key === this.select.value) || {}; }
  show() {
    const c = this.choice();
    this.nBox.hidden = !c.unit;
    if (c.unit) {
      this.unit.textContent = c.unit;
      this.n.max = String(c.max);
    }
    this.range.hidden = this.select.value !== 'custom';
  }
  query() {
    const q = new URLSearchParams({ period: this.select.value });
    if (this.choice().unit) q.set('n', this.n.value);
    if (this.select.value === 'custom') { q.set('from', this.from.value); q.set('to', this.to.value); }
    return q;
  }
}

// MultiSelect is a drop-down list with a check box left of each choice:
// the user ticks one or more ("All" / none ticked: every choice). value()
// is the values ticked, separated by commas ("" for all).
class MultiSelect {
  constructor(root, allLabel, onChange) {
    this.root = typeof root === 'string' ? $(root) : root;
    this.root.classList.add('multi');
    this.allLabel = allLabel;
    this.onChange = onChange;
    this.choices = [];
    this.values = new Set();
    this.button = h('button', { type: 'button', class: 'multi-button', 'aria-haspopup': 'true', 'aria-expanded': 'false' });
    this.panel = h('div', { class: 'multi-panel', role: 'group', hidden: true });
    this.root.replaceChildren(this.button, this.panel);
    this.button.textContent = allLabel;
    this.button.addEventListener('click', (e) => { e.stopPropagation(); this.open(this.panel.hidden); });
    document.addEventListener('click', (e) => { if (!this.root.contains(e.target)) this.open(false); });
    this.root.addEventListener('keydown', (e) => {
      if (e.key === 'Escape' && !this.panel.hidden) { e.stopPropagation(); this.open(false); this.button.focus(); }
    });
  }
  set disabled(v) { this.button.disabled = v; if (v) this.open(false); }
  open(on) {
    this.panel.hidden = !on;
    this.button.setAttribute('aria-expanded', on ? 'true' : 'false');
    if (on) { const first = this.panel.querySelector('input'); if (first) first.focus(); }
  }
  // setChoices shows [{label, value}] and ticks the values of value ("a,b").
  setChoices(choices, value) {
    this.choices = choices;
    this.values = new Set((value || '').split(',').filter((v) => choices.some((c) => c.value === v)));
    this.all = h('input', { type: 'checkbox' });
    this.all.addEventListener('change', () => { this.values.clear(); this.update(); this.onChange(); });
    this.boxes = choices.map((c) => {
      const box = h('input', { type: 'checkbox', value: c.value });
      box.addEventListener('change', () => {
        if (box.checked) this.values.add(c.value); else this.values.delete(c.value);
        this.update();
        this.onChange();
      });
      return box;
    });
    this.panel.replaceChildren(h('label', { class: 'multi-item multi-all' }, this.all, ' ' + this.allLabel),
      ...choices.map((c, i) => h('label', { class: 'multi-item' }, this.boxes[i], ' ' + c.label)));
    this.update();
  }
  setValue(value) { this.setChoices(this.choices, value); }
  everything() { return this.values.size === 0 || this.values.size === this.choices.length; }
  value() {
    if (this.everything()) return '';
    return this.choices.filter((c) => this.values.has(c.value)).map((c) => c.value).join(',');
  }
  label() {
    if (this.everything()) return this.allLabel;
    return this.choices.filter((c) => this.values.has(c.value)).map((c) => c.label).join(', ');
  }
  update() {
    this.all.checked = this.everything();
    this.boxes.forEach((b) => { b.checked = this.values.has(b.value); });
    this.button.textContent = this.label();
    this.button.title = this.label();
  }
}

function localInput(d) {
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

function showTab(name) {
  currentTab = name;
  for (const b of document.querySelectorAll('.tabs button')) {
    const on = b.dataset.tab === name;
    b.classList.toggle('active', on);
    b.setAttribute('aria-selected', on ? 'true' : 'false');
  }
  for (const p of document.querySelectorAll('.page')) p.hidden = p.id !== 'tab-' + name;
  if (name === 'recent') loadRecent();
  if (name === 'reports') loadReport(false);
}

// --- sites -----------------------------------------------------------------------------------

function selectedSite(kind) {
  const list = kind === 'reference' ? refs : sites;
  const urls = kind === 'reference' ? state.refs.urls : state.sites.urls;
  const i = list.table.selected;
  if (i < 0 || i >= urls.length) {
    alertBox('imon', 'Select a site in the list first.');
    return null;
  }
  return { url: urls[i], row: (kind === 'reference' ? state.refs.rows : state.sites.rows)[i] };
}

async function addSite(kind) {
  const input = kind === 'reference' ? $('refUrl') : $('siteUrl');
  const url = input.value.trim();
  if (!url) { input.focus(); return; }
  try {
    const r = await api('/api/sites/add', { url, kind });
    input.value = '';
    setStatus(r.message);
  } catch (e) { failed(e); }
}

function checkSelected(kind) {
  const site = selectedSite(kind);
  if (site) post('/api/check', { what: 'site', url: site.url });
}

async function siteAction(kind, action) {
  if (action === 'check' && kind === 'reference') return post('/api/check', { what: 'references' });
  const site = selectedSite(kind);
  if (!site) return;
  const name = kind === 'reference' ? 'reference site' : 'website';
  const checks = Number(String(site.row[3].text).replace(/,/g, '')) || 0;
  switch (action) {
    case 'check':
      return post('/api/check', { what: 'site', url: site.url });
    case 'every':
      return siteEveryDialog(site.url, site.row);
    case 'change': {
      const nu = await promptBox('Change address', 'New address for ' + site.url + ':', site.url);
      if (nu && nu !== site.url) post('/api/sites/change', { url: site.url, new: nu, kind });
      return;
    }
    case 'clear': {
      if (checks === 0) return alertBox('Clear history', site.url + ' has no recorded checks.');
      const text = [`Delete the ${fmt(checks)} recorded check(s) of ${site.url}?`,
        'The site stays monitored and its statistics start again from zero. This cannot be undone.'];
      if (kind === 'reference') text.push('The past internet availability is worked out from the reference sites, so it is recalculated without this site.');
      if (await choose('Clear history', text, ['Delete its history', 'Cancel'], 1) === 0) post('/api/sites/clear', { url: site.url });
      return;
    }
    case 'remove': {
      if (kind === 'reference' && state.refs.urls.length <= 1) {
        return alertBox('Remove', 'This is the last reference site. Add a replacement first, then remove this one.');
      }
      if (checks === 0) {
        if (await choose('Remove ' + name, 'Stop monitoring ' + site.url + '?', ['Remove', 'Cancel']) === 0) {
          post('/api/sites/remove', { url: site.url, kind });
        }
        return;
      }
      const answer = await choose('Remove ' + name, ['Stop monitoring ' + site.url + '?',
        `It has ${fmt(checks)} recorded check(s). Delete them too, or keep them for the reports (you can delete them later with Menu > Delete history of removed sites).`],
      ['Remove and delete its history', 'Remove, keep history', 'Cancel'], 1);
      if (answer === 0 || answer === 1) post('/api/sites/remove', { url: site.url, kind, deleteHistory: answer === 0 });
    }
  }
}

async function post(path, body) {
  try {
    const r = await api(path, body || {});
    if (r.message) setStatus(r.message);
    return r;
  } catch (e) { failed(e); return null; }
}

// --- reports ------------------------------------------------------------------------------

const reportPeriod = new PeriodPicker({ select: 'period', nBox: 'nBox', n: 'periodN', unit: 'periodUnit', range: 'rangeBox', from: 'from', to: 'to' },
  () => { report.pager.page = 0; detailPager.page = 0; loadReport(false); });

function periodQuery() { return reportPeriod.query(); }

let reportSeq = 0;
let categories = [];
let detail = { cat: '', kind: '', result: '' };

async function loadReport(keepPage) {
  const seq = ++reportSeq;
  try {
    const r = await api('/api/report?' + periodQuery());
    if (seq !== reportSeq) return;
    $('kpi').textContent = r.window + '\n' + r.summary.join('\n');
    categories = r.categories;
    const page = report.pager.page;
    report.table.empty = 'No data in this period.';
    report.set(r.columns, r.rows);
    if (keepPage) { report.pager.page = page; report.pager.clamp(); report.pager.render(); report.show(); }
    const i = categories.findIndex((c) => c.Key === detail.cat);
    report.table.selected = i;
    report.show();
    if (detail.cat) loadDetails();
  } catch (e) {
    if (seq !== reportSeq) return;
    if (e instanceof Locked) return showLocked();
    $('kpi').textContent = e.message;
    report.set([], []);
  }
}

function selectCategory(i) {
  const c = categories[i];
  if (!c) return;
  detail.cat = c.Key;
  detail.kind = c.Kind;
  detailPager.page = 0;
  loadDetails();
}

let detailSeq = 0;
async function loadDetails() {
  if (!detail.cat) return;
  const seq = ++detailSeq;
  const q = periodQuery();
  q.set('cat', detail.cat);
  q.set('kind', detail.kind);
  q.set('result', detail.result);
  q.set('page', detailPager.page);
  q.set('per', detailPager.per);
  try {
    const d = await api('/api/details?' + q);
    if (seq !== detailSeq) return;
    detail.result = d.result;
    $('detailLabel').textContent = d.label;
    $('detailShares').textContent = d.shares || '';
    detailResult.setChoices(d.filters.labels.map((l, i) => ({ label: l, value: d.filters.values[i] })), d.result);
    detailResult.disabled = false;
    for (const id of ['detailCSV', 'detailPDF', 'detailEmail', 'detailSchedule']) $(id).disabled = false;
    detailTable.setColumns(d.columns);
    detailPager.page = d.page;
    detailPager.setTotal(d.total);
    detailTable.setRows(d.rows);
  } catch (e) {
    if (seq === detailSeq) failed(e);
  }
}

function detailQuery() {
  const q = periodQuery();
  q.set('cat', detail.cat);
  q.set('kind', detail.kind);
  q.set('result', detail.result);
  return q;
}

// sendMail asks who receives it, then sends what ("report", "details",
// "incidents", "checks") with the report period / row in query.
async function sendMail(what, title, description, query) {
  if (!state.email.configured) {
    await alertBox(title, 'Set up email first: choose your email and the addresses that receive the reports.');
    if (!(await emailSettings())) return;
  }
  const to = h('input', { type: 'text', value: state.email.to || '', spellcheck: 'false', placeholder: 'one or more addresses, separated by commas' });
  const msg = messageBox();
  dialog(title, [h('p', null, description), h('p', { class: 'note' }, 'Sent with: ' + state.email.sender + '.'),
    h('div', { class: 'form-grid' }, h('label', null, 'Send to:'), to), msg], [
    { text: 'Send', primary: true, action: async () => {
      say(msg, 'Sending...');
      try {
        const r = await api('/api/email/send' + (query ? '?' + query : ''), { what, to: to.value });
        setStatus(r.message);
        return true;
      } catch (e) {
        say(msg, e.message, 'bad');
        return false;
      }
    } },
    { text: 'Cancel' }]);
}

function emailReport() {
  sendMail('report', 'Email report', 'Email the report of the selected period (key figures in the mail, PDF and CSV attached).', periodQuery());
}

function emailDetails() {
  if (!detail.cat) return;
  const filter = detail.result ? 'only the ' + detailResult.label() + ' checks' : 'every check';
  const name = detail.cat === 'internet' ? 'the internet' : detail.cat;
  sendMail('details', 'Email these checks', `Email the checks of ${name} in the selected period (${filter}), as PDF and CSV (the newest 5,000 in the PDF, 50,000 in the CSV).`, detailQuery());
}

// --- notifications ---------------------------------------------------------------------------

let lastAlert = null;
function showAlerts(alerts, first) {
  const newest = alerts.length ? alerts[alerts.length - 1].id : 0;
  if (first || lastAlert === null) { lastAlert = newest; return; } // only what happens from now on
  for (const a of alerts) {
    if (a.id <= lastAlert) continue;
    toast(a.title, a.text, a.down);
    if ('Notification' in window && Notification.permission === 'granted') {
      try { new Notification('imon: ' + a.title, { body: a.text, icon: '/icon-192.png', tag: 'imon-' + a.id }); } catch (e) { /* not allowed here */ }
    }
  }
  lastAlert = Math.max(lastAlert, newest);
}

function toast(title, text, down) {
  const el = h('div', { class: 'toast' + (down ? ' down' : ''), role: 'status' }, h('strong', null, title), text);
  el.addEventListener('click', () => el.remove());
  $('toasts').append(el);
  setTimeout(() => el.remove(), 15000);
}

// --- recent checks -------------------------------------------------------------------------

// the Result filters: tick one or more results
const recentResult = new MultiSelect('rResult', 'All results', () => { recentPager.page = 0; loadRecent(true); });
const detailResult = new MultiSelect('result', 'All checks', () => { detail.result = detailResult.value(); detailPager.page = 0; loadDetails(); });
detailResult.disabled = true;

const recentPeriod = new PeriodPicker({ select: 'rPeriod', nBox: 'rNBox', n: 'rN', unit: 'rUnit', range: 'rRangeBox', from: 'rFrom', to: 'rTo' },
  () => { recentPager.page = 0; loadRecent(true); });

// recentQuery is the filters of the recent checks (the list, the email and the files use them).
function recentQuery() {
  const q = recentPeriod.query();
  for (const [name, id] of [['url', 'rUrl'], ['error', 'rError']]) {
    if ($(id).value) q.set(name, $(id).value);
  }
  if (recentResult.value()) q.set('result', recentResult.value());
  return q;
}

// setChoices refills a filter list, keeping its choice.
function setChoices(sel, first, values) {
  const keep = sel.value;
  sel.replaceChildren(h('option', { value: '' }, first), ...values.map((v) => h('option', { value: v }, v)));
  sel.value = values.includes(keep) ? keep : '';
}

let recentSeq = 0;
let recentFilterText = '';
async function loadRecent(showErrors) {
  const seq = ++recentSeq;
  try {
    const q = recentQuery();
    q.set('page', recentPager.page);
    q.set('per', recentPager.per);
    const r = await api('/api/recent?' + q);
    if (seq !== recentSeq) return;
    setChoices($('rUrl'), 'All addresses', r.urls);
    setChoices($('rError'), 'All errors', r.errors);
    $('recentText').textContent = r.text;
    recentFilterText = r.filter;
    recentTable.setColumns(r.columns);
    recentTable.empty = 'No checks match these filters.';
    recentPager.page = r.page;
    recentPager.setTotal(r.total);
    recentTable.setRows(r.rows);
  } catch (e) {
    if (seq !== recentSeq) return;
    if (e instanceof Locked) showLocked();
    else if (showErrors) failed(e);
  }
}

// --- email settings --------------------------------------------------------------------------
//
// First "Which email do you use?" (Use Gmail, Use Outlook.com / Hotmail ...),
// then that service: "Sign in with Google" (the provider asks for permission)
// or its app password with the steps to create one. "Other email or my own
// mail server" has every setting, for experts.

let emailInfo = null;

// emailSettings resolves with true when the settings were saved.
function emailSettings() {
  return new Promise(async (resolve) => {
    try {
      emailInfo = await api('/api/email');
    } catch (e) { failed(e); resolve(false); return; }
    const s = emailInfo.settings;
    const done = (saved) => resolve(saved);
    if (s.mode === 'signin' || s.mode === 'password') {
      const p = emailInfo.presets.find((x) => x.id === s.preset);
      if (p) return servicePage(p, s.mode === 'signin' && p.signIn ? 'signin' : 'password', done);
    }
    if (s.mode === 'advanced') return advancedPage(done);
    chooser(done);
  });
}

function chooser(done) {
  let picked = false;
  const grid = h('div', { class: 'choice-grid' }, emailInfo.presets.map((p) => h('button', {
    type: 'button', onclick: () => { picked = true; servicePage(p, p.signIn ? 'signin' : 'password', done); },
  }, p.label, h('small', null, p.detail))), h('button', {
    type: 'button', class: 'wide', onclick: () => { picked = true; advancedPage(done); },
  }, 'Other email or my own mail server (advanced)', h('small', null, 'any mail (SMTP) server: your company\'s or your own')));
  dialog('Email reports', [h('p', null, 'Which email do you use? imon sends the reports from that account to the addresses you choose.'), grid],
    [{ text: 'Cancel' }], () => { if (!picked) done(false); });
}

// scheduleFields: recipients and the automatic report (every page).
function scheduleFields(defaultTo) {
  const s = emailInfo.settings;
  const to = h('input', { type: 'text', value: s.to || defaultTo || '', placeholder: 'one or more addresses, separated by commas', spellcheck: 'false' });
  const schedule = h('select', null, emailInfo.schedules.map((c) => h('option', { value: c.Value }, c.Label)));
  schedule.value = s.schedule || '';
  const hour = h('select', null, Array.from({ length: 24 }, (_, i) => h('option', { value: String(i) }, String(i).padStart(2, '0') + ':00')));
  hour.value = String(s.hour || 0);
  return {
    rows: [h('label', null, 'Send reports to:'), to, h('label', null, 'Automatic report:'), schedule, h('label', null, 'Send it at:'), hour],
    read: () => ({ to: to.value, schedule: schedule.value, hour: +hour.value }),
    to,
  };
}

function messageBox() { return h('div', { class: 'message', hidden: true }); }
function say(box, text, kind) {
  box.hidden = false;
  box.className = 'message ' + (kind || '');
  box.textContent = text;
}

// emailButtons: Send test email / Save / Back / Cancel (+ extra on the left).
function emailButtons(read, msg, done, extra) {
  let saved = false;
  const buttons = [];
  if (extra) buttons.push(extra);
  buttons.push(
    { text: 'Send test email', action: async () => {
      say(msg, 'Sending a test email...');
      try { const r = await confirmed('/api/email/test', read(), msg); if (r) say(msg, r.message, 'good'); } catch (e) { say(msg, e.message, 'bad'); }
      return false;
    } },
    { text: 'Save', primary: true, action: async () => {
      try {
        const r = await confirmed('/api/email/save', read(), msg);
        if (!r) return false;
        setStatus(r.message);
        saved = true;
        return true;
      } catch (e) { say(msg, e.message, 'bad'); return false; }
    } },
    { text: '‹ Back', action: () => { saved = 'back'; return true; } },
    { text: 'Cancel' });
  const onClose = () => {
    if (saved === 'back') chooser(done);
    else done(saved === true);
  };
  return { buttons, onClose };
}

// confirmed posts form; when the server asks for a confirmation (a password
// that does not look like an app password) the user is asked in the page.
async function confirmed(path, form, msg) {
  const key = JSON.stringify(form);
  if (msg.dataset.force === key) form = Object.assign({}, form, { force: true }); // confirmed by clicking again
  try {
    return await api(path, form);
  } catch (e) {
    if (!e.confirm) throw e;
    say(msg, e.message.replace(/\.$/, '') + '. To use this password anyway, click the button again.', 'bad');
    msg.dataset.force = key;
    return null;
  }
}

function servicePage(p, mode, done) {
  if (mode === 'signin') return signInPage(p, done);
  return passwordPage(p, done);
}

function signInPage(p, done) {
  const s = emailInfo.settings;
  let account = s.mode === 'signin' && s.preset === p.id ? s.account : '';
  const viaLocalhost = ['localhost', '127.0.0.1', '[::1]'].includes(location.hostname);
  let signInState = '';
  let polling = null;
  const accountText = h('span', { class: 'account' }, account ? 'Signed in as ' + account : 'Not signed in yet');
  const msg = messageBox();
  const sched = scheduleFields(account);
  const signInButton = h('button', { type: 'button', class: 'primary' }, account ? 'Sign in with another account...' : p.signIn + '...');
  signInButton.addEventListener('click', async () => {
    const win = window.open('', '_blank'); // opened now: a window opened later would be blocked
    try {
      const r = await api('/api/email/signin', { preset: p.id });
      signInState = r.state;
      if (win) win.location = r.url; else window.open(r.url, '_blank');
      accountText.textContent = 'Waiting for the sign-in in the browser tab...';
      say(msg, `Sign in with your ${p.name} account in the new tab and allow imon to send email. Then come back here.`);
      clearInterval(polling);
      polling = setInterval(async () => {
        try {
          const res = await api('/api/email/signin/result?state=' + encodeURIComponent(signInState));
          if (res.status === 'waiting') return;
          clearInterval(polling);
          if (res.status === 'done') {
            account = res.account;
            accountText.textContent = 'Signed in as ' + account;
            signInButton.textContent = 'Sign in with another account...';
            if (!sched.to.value) sched.to.value = account;
            say(msg, 'Signed in. Click "Send test email" to try it, then "Save".', 'good');
          } else {
            accountText.textContent = account ? 'Signed in as ' + account : 'Not signed in yet';
            say(msg, res.error, 'bad');
          }
        } catch (e) { clearInterval(polling); say(msg, e.message, 'bad'); }
      }, 1500);
    } catch (e) {
      if (win) win.close();
      say(msg, e.message, 'bad');
    }
  });
  const read = () => Object.assign({ mode: 'signin', preset: p.id, state: signInState }, sched.read());
  let switched = false;
  const extra = p.passwordName ? { text: 'Use ' + article(p.passwordName) + ' instead', left: true, action: () => { switched = true; return true; } } : null;
  const eb = emailButtons(read, msg, done, extra);
  const onClose = () => {
    clearInterval(polling);
    if (switched) passwordPage(p, done); else eb.onClose();
  };
  dialog('Email reports with ' + p.name, [
    h('p', null, `Click "${p.signIn}" and sign in with your ${p.name} account. ${p.permission}`),
    h('p', null, 'The reports are sent from your account to the addresses below.'),
    viaLocalhost ? null : h('p', { class: 'note' }, `The sign-in needs imon's window at http://localhost:${location.port}: if it does not finish, open that address ` +
      `(on a Chromebook: Settings > About ChromeOS > Developers > Linux development environment > Port forwarding, add port ${location.port}).`),
    h('div', { class: 'form-grid' }, h('label', null, 'Account:'), accountText, h('span'), h('div', null, signInButton), sched.rows),
    msg], eb.buttons, onClose);
}

function passwordPage(p, done) {
  const s = emailInfo.settings;
  const mine = s.mode === 'password' && s.preset === p.id;
  const address = h('input', { type: 'email', value: mine ? s.username : '', placeholder: 'you@' + (p.exampleDomain || 'example.com'), spellcheck: 'false' });
  const password = h('input', { type: 'password', placeholder: mine && s.passwordSaved ? 'saved - leave empty to keep it' : '', autocomplete: 'new-password' });
  const sched = scheduleFields(mine ? s.username : '');
  const msg = messageBox();
  const body = [h('ol', { class: 'steps' }, p.steps.map((t) => h('li', null, t)))];
  if (p.openLabel) body.push(h('div', null, h('button', { type: 'button', onclick: () => window.open(p.passwordURL, '_blank', 'noopener') }, p.openLabel + '...')));
  if (p.note) body.push(h('p', { class: 'note' }, p.note));
  if (p.signInMissing) body.push(h('p', { class: 'note' }, `("${p.signInMissing}" is not set up in this copy of imon.)`));
  body.push(h('div', { class: 'form-grid' },
    h('label', null, 'Your email address:'), address,
    h('label', null, p.passwordName.charAt(0).toUpperCase() + p.passwordName.slice(1) + ':'), password,
    sched.rows), msg);
  const read = () => Object.assign({ mode: 'password', preset: p.id, address: address.value.trim(), password: password.value }, sched.read());
  let switched = false;
  const extra = p.signIn ? { text: p.signIn + ' instead', left: true, action: () => { switched = true; return true; } } : null;
  const eb = emailButtons(read, msg, done, extra);
  dialog('Email reports with ' + p.name, body, eb.buttons, () => { if (switched) signInPage(p, done); else eb.onClose(); });
}

function advancedPage(done) {
  const s = emailInfo.settings;
  const mine = s.mode === 'advanced';
  const host = h('input', { type: 'text', value: mine ? s.host : '', placeholder: 'smtp.example.com', spellcheck: 'false' });
  const port = h('input', { type: 'number', class: 'narrow', value: String(mine && s.port ? s.port : 587), min: '1', max: '65535' });
  const security = h('select', null, emailInfo.securities.map((c) => h('option', { value: c.Value }, c.Label)));
  security.value = mine && s.security ? s.security : 'starttls';
  security.addEventListener('change', () => {
    if (['', '587', '465', '25'].includes(port.value)) port.value = { starttls: '587', tls: '465', none: '25' }[security.value];
  });
  const username = h('input', { type: 'text', value: mine ? s.username : '', placeholder: 'usually your email address', spellcheck: 'false' });
  const password = h('input', { type: 'password', placeholder: mine && s.passwordSaved ? 'saved - leave empty to keep it' : '', autocomplete: 'new-password' });
  const from = h('input', { type: 'text', value: mine ? s.from : '', placeholder: 'imon <you@example.com>', spellcheck: 'false' });
  const sched = scheduleFields('');
  const msg = messageBox();
  const read = () => Object.assign({ mode: 'advanced', host: host.value.trim(), port: +port.value, security: security.value,
    username: username.value.trim(), password: password.value, from: from.value.trim() }, sched.read());
  const eb = emailButtons(read, msg, done);
  dialog('Email settings (advanced)', [
    h('p', null, 'For experts: any mail (SMTP) server, for example your company\'s or your own. Ask your email provider or IT department for the server, port and security.'),
    h('div', { class: 'form-grid' }, h('label', null, 'Mail server:'), host, h('label', null, 'Port:'), port, h('label', null, 'Security:'), security,
      h('label', null, 'User name:'), username, h('label', null, 'Password:'), password, h('label', null, 'From:'), from, sched.rows), msg],
  eb.buttons, eb.onClose);
}

function article(s) { return (/^[aeiou]/i.test(s) ? 'an ' : 'a ') + s; }

// --- menu -----------------------------------------------------------------------------------

function toggleMenu(open) {
  const menu = $('menu');
  menu.hidden = open === undefined ? !menu.hidden : !open;
  $('menuButton').setAttribute('aria-expanded', menu.hidden ? 'false' : 'true');
}

async function menuAction(what) {
  toggleMenu(false);
  switch (what) {
    case 'email':
      return emailSettings();
    case 'removed': {
      try {
        const r = await api('/api/removed');
        if (r.urls.length === 0) return alertBox('Removed sites', 'There is no history of removed sites: every recorded check belongs to a monitored site.');
        const list = h('ul', { class: 'list' }, r.urls.map((u) => h('li', null, u)));
        const answer = await choose('Removed sites', [`${r.urls.length} site(s) that are no longer monitored still have ${fmt(r.total)} recorded check(s):`, list, 'Delete them? This cannot be undone.'],
          ['Delete their history', 'Cancel'], 1);
        if (answer === 0) post('/api/removed/delete', {});
      } catch (e) { failed(e); }
      return;
    }
    case 'help':
      return showHelp(0);
    case 'schedules':
      return schedulesDialog();
    case 'keep':
      return keepHistoryDialog();
    case 'about':
      return alertBox('About imon', `imon ${state.app.version}\nInternet & website availability monitor\n\nYour data: ${state.app.dataDir}\n\nCopyright (c) 2026 Alejandro Castaneda\nMIT License - https://github.com/kehsiaocuba-ux/imon`);
    case 'quit':
      if (await choose('Stop imon', 'Stop imon? Monitoring stops until you open imon again from the app launcher.', ['Stop imon', 'Cancel'], 1) === 0) {
        await post('/api/quit', {});
        document.body.replaceChildren(h('div', { class: 'locked' }, h('div', { class: 'dialog' }, h('h2', null, 'imon is stopped'),
          h('p', null, 'Monitoring is stopped. Open imon from the app launcher to start it again. You can close this window.'))));
      }
  }
}

// --- how often a website is checked, how much history is kept -------------------------------------

async function siteEveryDialog(url, row) {
  const internet = state.settings.interval;
  const current = row[row.length - 1].text; // "with the internet" or "1 hour"
  const mode = h('select', null, h('option', { value: 'internet' }, `With the internet (every ${intervalText(internet)})`),
    h('option', { value: 'own' }, 'Every:'));
  const n = h('input', { type: 'number', min: '1', class: 'narrow', value: '1' });
  const unit = h('select', null, state.intervalUnits.map((u) => h('option', { value: String(u.Seconds) }, u.Name)));
  const all = h('input', { type: 'checkbox' });
  if (current !== 'with the internet') {
    mode.value = 'own';
    const [num, name] = current.split(' ');
    n.value = num;
    const u = state.intervalUnits.find((x) => x.Name.startsWith(name.replace(/s$/, '')));
    if (u) unit.value = String(u.Seconds);
  } else {
    unit.value = '3600';
  }
  const sync = () => { n.disabled = unit.disabled = mode.value !== 'own'; };
  mode.addEventListener('change', sync);
  sync();
  const msg = messageBox();
  dialog('Check every', [h('p', null, `How often is ${url} checked? The internet is checked every ${intervalText(internet)} (top of the window); ` +
    'a website can be checked less often - every hour, for example - or more often. The reference sites are checked with it, so its failures can always be told from internet outages.'),
  h('div', { class: 'form-grid' }, h('label', null, 'Check:'), mode, h('label', null, 'Every:'), h('div', { class: 'row' }, n, unit),
    h('span'), h('label', { class: 'check' }, all, ' Use this for every website')), msg], [
    { text: 'Save', primary: true, action: async () => {
      const seconds = mode.value === 'own' ? Number(n.value) * Number(unit.value) : 0;
      if (mode.value === 'own' && (!Number.isInteger(Number(n.value)) || Number(n.value) < 1)) { say(msg, 'Type a whole number.', 'bad'); return false; }
      try {
        const r = await api('/api/sites/interval', { url, seconds, all: all.checked });
        setStatus(r.message);
        return true;
      } catch (e) { say(msg, e.message, 'bad'); return false; }
    } },
    { text: 'Cancel' }]);
}

function intervalText(seconds) {
  for (const [s, name] of [[3600, 'hour'], [60, 'minute']]) {
    if (seconds >= s && seconds % s === 0) { const n = seconds / s; return `${n} ${name}${n === 1 ? '' : 's'}`; }
  }
  return `${seconds} seconds`;
}

async function keepHistoryDialog() {
  let info;
  try { info = await api('/api/history'); } catch (e) { failed(e); return; }
  const choice = h('select', null, info.choices.map((l, i) => h('option', { value: String(i) }, l)));
  choice.value = String(info.choice);
  const n = h('input', { type: 'number', min: '1', class: 'narrow', value: String(info.n) });
  const sync = () => { n.disabled = choice.value === '0'; };
  choice.addEventListener('change', sync);
  sync();
  const msg = messageBox();
  dialog('Keep history', [h('p', null, 'imon deletes the days of history older than you choose, once a day, so a long history never slows it down (the reports can only cover the history kept).'),
    h('p', { class: 'note' }, 'Now: ' + info.size),
    h('div', { class: 'form-grid' }, h('label', null, 'History:'), choice, h('label', null, 'Older than:'), n), msg], [
    { text: 'Save', primary: true, action: async () => {
      if (choice.value !== '0' && !(await confirmBox('Keep history', 'The history older than that will be deleted now. This cannot be undone.', 'Delete it'))) return false;
      try {
        const r = await api('/api/history/keep', { choice: Number(choice.value), n: n.value });
        setStatus(r.message);
        return true;
      } catch (e) { say(msg, e.message, 'bad'); return false; }
    } },
    { text: 'Cancel' }]);
}

// confirmBox asks yes / no over an open dialog (the browser's own box).
async function confirmBox(title, text) { return window.confirm(title + '\n\n' + text); }

// --- scheduled reports ---------------------------------------------------------------------------
//
// Schedule... next to Email... (Reports: the report, and the checks of the
// selected row; Incidents; Recent checks) and Menu > Scheduled reports...

async function newSchedule(what, query) {
  const q = query || new URLSearchParams();
  q.set('what', what);
  try {
    const r = await api('/api/schedules/new?' + q);
    scheduleDialog(r.schedule, r.what, r.choices, r.form, r.emailReady, true);
  } catch (e) { failed(e); }
}

// scheduleDialog edits a schedule: what it makes, the period (a preset,
// "Last ..." any number of minutes to years, or "From ... to ..."), how
// often it runs (every N minutes, hours, days, weeks or months from its
// first run), the files and where they go.
function scheduleDialog(sc, what, choices, form, emailReady, isNew) {
  const name = h('input', { type: 'text', value: sc.name });
  const period = h('select', null, choices.periods.map((p) => h('option', { value: p.value }, p.label)));
  period.value = form.period;
  const lastN = h('input', { type: 'number', min: '1', class: 'narrow', value: String(form.n), 'aria-label': 'Number' });
  const lastUnit = h('select', { 'aria-label': 'Unit' }, choices.lastUnits.map((u) => h('option', { value: u.value }, u.label)));
  lastUnit.value = form.unit;
  const since = h('input', { type: 'datetime-local', value: form.since, 'aria-label': 'From' });
  const until = h('input', { type: 'datetime-local', value: form.until || localInput(new Date()), 'aria-label': 'To' });
  const untilRun = h('input', { type: 'checkbox', checked: form.untilRun });
  const every = h('input', { type: 'number', min: '1', class: 'narrow', value: String(form.every), 'aria-label': 'Every' });
  const everyUnit = h('select', { 'aria-label': 'Unit' }, choices.everyUnits.map((u) => h('option', { value: u.value }, u.label)));
  everyUnit.value = form.everyUnit || 'days';
  const start = h('input', { type: 'datetime-local', value: form.start, 'aria-label': 'First run' });
  const next = h('span', { class: 'note' });
  const formats = h('select', null, choices.formats.map((f, i) => h('option', { value: String(i) }, f.label)));
  formats.value = String(Math.max(0, choices.formats.findIndex((f) => f.formats.join() === (sc.formats || []).join())));
  const email = h('input', { type: 'checkbox', checked: sc.email });
  const to = h('input', { type: 'text', value: (sc.to || []).join(', '), placeholder: 'one or more addresses, separated by commas' });
  const subject = h('input', { type: 'text', value: sc.subject || '' });
  const save = h('input', { type: 'checkbox', checked: sc.save });
  const folder = h('input', { type: 'text', value: sc.folder || '' });
  const fileName = h('input', { type: 'text', value: sc.file_name || '', placeholder: 'imon-{what}-{from}-to-{to} (.pdf / .csv are added)' });
  const overwrite = h('input', { type: 'checkbox', checked: sc.overwrite });
  const lastBox = h('span', { class: 'inline' }, 'Last', lastN, lastUnit);
  const hint = h('span', { class: 'note' });
  const rangeBox = h('span', { class: 'inline wrap' }, 'From', since, 'to', until, h('label', { class: 'check' }, untilRun, ' the time it runs'));
  const periodKey = () => (period.value === choices.lastN ? `last-${lastN.value}${lastUnit.value}` : period.value);
  const request = () => ({
    schedule: Object.assign({}, sc, {
      name: name.value.trim() || what, period: periodKey(), every: Number(every.value), every_unit: everyUnit.value,
      formats: choices.formats[Number(formats.value)].formats, email: email.checked, subject: subject.value, save: save.checked,
      folder: folder.value, file_name: fileName.value, overwrite: overwrite.checked,
    }),
    start: start.value, since: since.value, until: untilRun.checked ? '' : until.value, to: to.value,
  });
  let previewSeq = 0;
  const preview = async () => {
    const seq = ++previewSeq;
    try {
      const r = await api('/api/schedules/save', Object.assign(request(), { preview: true }));
      if (seq === previewSeq) next.textContent = r.next ? 'Next runs: ' + r.next : '';
    } catch (e) { if (seq === previewSeq) next.textContent = ''; }
  };
  // the name follows the repeat ("Every 4 hours: ...") until the user types one
  const repeatText = () => {
    const n = Number(every.value);
    const unit = everyUnit.value;
    return n > 1 ? `Every ${n} ${unit}` : 'Every ' + unit.replace(/s$/, '');
  };
  let autoName = name.value === repeatText() + ': ' + what ? name.value : '';
  const rename = () => {
    if (autoName && name.value === autoName) {
      autoName = repeatText() + ': ' + what;
      name.value = autoName;
    }
  };
  for (const el of [every, everyUnit]) el.addEventListener('change', rename);
  every.addEventListener('input', rename);
  const sync = () => {
    lastBox.hidden = period.value !== choices.lastN;
    hint.textContent = (choices.hints || {})[period.value] || '';
    hint.hidden = !hint.textContent;
    rangeBox.hidden = period.value !== 'custom';
    until.disabled = untilRun.checked;
    to.disabled = subject.disabled = !email.checked;
    folder.disabled = fileName.disabled = overwrite.disabled = !save.checked;
  };
  for (const el of [period, untilRun, email, save]) el.addEventListener('change', sync);
  for (const el of [every, everyUnit, start]) el.addEventListener('change', preview);
  every.addEventListener('input', preview);
  sync();
  preview();
  const msg = messageBox();
  const submit = async (runNow) => {
    if (email.checked && !emailReady) { say(msg, 'Email is not set up yet: open Menu > Email settings... first, or only save the files.', 'bad'); return false; }
    if (everyUnit.value === 'minutes' && Number(every.value) < choices.minMinutes) {
      say(msg, `A schedule runs at most every ${choices.minMinutes} minutes.`, 'bad');
      return false;
    }
    try {
      const res = await api('/api/schedules/save', Object.assign(request(), { runNow }));
      setStatus(res.message);
      return true;
    } catch (e) { say(msg, e.message, 'bad'); return false; }
  };
  dialog('Schedule ' + what, [
    h('p', null, `imon makes ${what} automatically, for the period you choose, and emails the files and / or saves them in a folder. ` +
      'It must be running at that time; a run it missed is made the next time it runs.'),
    h('p', { class: 'note' }, choices.tokens),
    h('div', { class: 'form-grid' },
      h('label', null, 'Name:'), name, h('label', null, 'Makes:'), h('span', null, what),
      h('label', null, 'Period:'), h('div', { class: 'stack' }, period, hint, lastBox, rangeBox),
      h('label', null, 'Repeat every:'), h('span', { class: 'inline' }, every, everyUnit),
      h('label', null, 'First run:'), h('div', { class: 'stack' }, start, next),
      h('label', null, 'Files:'), formats,
      h('span'), h('label', { class: 'check' }, email, ' Email them'),
      h('label', null, 'To:'), to, h('label', null, 'Subject:'), subject,
      h('span'), h('label', { class: 'check' }, save, ' Save them in a folder'),
      h('label', null, 'Folder:'), folder, h('label', null, 'File name:'), fileName,
      h('span'), h('label', { class: 'check' }, overwrite, ' Replace a file with the same name (otherwise " (2)" is added)')),
    msg], [
    { text: 'Save', primary: true, action: () => submit(false) },
    { text: 'Save and run now', action: () => submit(true) },
    { text: 'Cancel' }]);
  document.querySelector('#modal .dialog').classList.add('wide');
}

async function schedulesDialog() {
  let r;
  try { r = await api('/api/schedules'); } catch (e) { failed(e); return; }
  const list = h('div', { class: 'schedule-list' });
  if (r.schedules.length === 0) {
    list.append(h('p', { class: 'note' }, 'No scheduled reports yet: use Schedule... next to Email... on the Reports, Incidents and Recent checks tabs.'));
  }
  for (const item of r.schedules) {
    const sc = item.schedule;
    const act = async (action) => {
      if (action === 'delete' && !(await confirmBox('Scheduled reports', `Delete the scheduled report "${sc.name}"?`))) return;
      try {
        const res = await api('/api/schedules/action', { id: sc.id, action });
        setStatus(res.message);
        schedulesDialog();
      } catch (e) { failed(e); }
    };
    list.append(h('div', { class: 'schedule' },
      h('strong', null, sc.name), h('div', null, item.text), h('div', { class: 'note' }, 'Next: ' + item.next + (item.last ? ' - last: ' + item.last : '')),
      h('div', { class: 'row' },
        h('button', { type: 'button', onclick: () => scheduleDialog(sc, item.what, item.choices, item.form, r.emailReady, false) }, 'Edit...'),
        h('button', { type: 'button', onclick: () => act('run') }, 'Run now'),
        h('button', { type: 'button', onclick: () => act(sc.paused ? 'resume' : 'pause') }, sc.paused ? 'Resume' : 'Pause'),
        h('button', { type: 'button', onclick: () => act('delete') }, 'Delete'))));
  }
  dialog('Scheduled reports', [h('p', null, 'Reports, lists of checks and incidents imon makes automatically, emails and / or saves as files.'), list],
    [{ text: 'Close', primary: true }]);
  document.querySelector('#modal .dialog').classList.add('wide');
}

// --- help -------------------------------------------------------------------------------------
//
// The guide: how to run and administer imon (the app and the command line),
// with examples. The topics come from imon (package help).

async function showHelp(index) {
  let topics;
  try {
    topics = (await api('/api/help')).topics;
  } catch (e) { failed(e); return; }
  const text = h('pre', { class: 'help-text', tabindex: '0' });
  const nav = h('nav', { class: 'help-nav', 'aria-label': 'Topics' });
  const select = (i) => {
    text.textContent = topics[i].body;
    text.scrollTop = 0;
    [...nav.children].forEach((b, j) => b.classList.toggle('active', j === i));
  };
  topics.forEach((t, i) => nav.append(h('button', { type: 'button', onclick: () => select(i) }, t.title)));
  dialog('imon - Help', h('div', { class: 'help' }, nav, text), [
    { text: 'The guide as PDF', left: true, action: () => { window.open('/guide.pdf', '_blank'); return false; } },
    { text: 'Video: the command line', left: true, action: () => { window.open('/video.mp4', '_blank'); return false; } },
    { text: 'Close', primary: true }]);
  document.querySelector('#modal .dialog').classList.add('wide');
  select(index || 0);
}

// --- wiring ---------------------------------------------------------------------------------

function wire() {
  for (const b of document.querySelectorAll('.tabs button')) b.addEventListener('click', () => showTab(b.dataset.tab));
  $('siteForm').addEventListener('submit', (e) => { e.preventDefault(); addSite('user'); });
  $('refForm').addEventListener('submit', (e) => { e.preventDefault(); addSite('reference'); });
  for (const b of document.querySelectorAll('[data-site]')) b.addEventListener('click', () => siteAction('user', b.dataset.site));
  for (const b of document.querySelectorAll('[data-ref]')) b.addEventListener('click', () => siteAction('reference', b.dataset.ref));
  $('checkAll').addEventListener('click', () => post('/api/check', { what: 'all' }));
  $('speedTest').addEventListener('click', () => post('/api/speedtest', {}));
  $('intervalN').addEventListener('change', changeInterval);
  $('intervalUnit').addEventListener('change', changeInterval);
  $('menuButton').addEventListener('click', (e) => { e.stopPropagation(); toggleMenu(); });
  document.addEventListener('keydown', (e) => { if (e.key === 'F1') { e.preventDefault(); showHelp(0); } });
  document.addEventListener('click', (e) => { if (!$('menu').contains(e.target)) toggleMenu(false); });
  for (const b of document.querySelectorAll('[data-menu]')) b.addEventListener('click', () => menuAction(b.dataset.menu));
  $('optOneCore').addEventListener('change', (e) => post('/api/settings', { oneCore: e.target.checked }));
  $('optAutostart').addEventListener('change', (e) => post('/api/settings', { autostart: e.target.checked }));

  for (const id of ['rUrl', 'rError']) $(id).addEventListener('change', () => { recentPager.page = 0; loadRecent(true); });
  $('rReset').addEventListener('click', () => {
    recentPeriod.select.value = 'all';
    recentPeriod.show();
    for (const id of ['rUrl', 'rError']) $(id).value = '';
    recentResult.setValue('');
    recentPager.page = 0;
    loadRecent(true);
  });
  $('emailReport').addEventListener('click', emailReport);
  $('detailEmail').addEventListener('click', emailDetails);
  $('incidentEmail').addEventListener('click', () => sendMail('incidents', 'Email incidents',
    'Email every incident of your websites (the ongoing ones in the mail, all of them as PDF and CSV).'));
  $('recentEmail').addEventListener('click', () => sendMail('checks', 'Email these checks',
    'Email the checks shown with the filters above (' + recentFilterText + '): the newest 5,000 as PDF and the newest 50,000 as CSV ("Save as CSV" saves all of them).', recentQuery()));
  $('optNotify').addEventListener('change', (e) => {
    post('/api/settings', { notifications: e.target.checked });
    if (e.target.checked && 'Notification' in window && Notification.permission === 'default') Notification.requestPermission();
  });
  $('reportCSV').addEventListener('click', () => download('/export/report.csv?' + periodQuery()));
  $('reportPDF').addEventListener('click', () => download('/export/report.pdf?' + periodQuery()));
  $('detailCSV').addEventListener('click', () => download('/export/details.csv?' + detailQuery()));
  $('detailPDF').addEventListener('click', () => download('/export/details.pdf?' + detailQuery()));
  $('incidentCSV').addEventListener('click', () => download('/export/incidents.csv'));
  $('incidentPDF').addEventListener('click', () => download('/export/incidents.pdf'));
  $('recentCSV').addEventListener('click', () => { download('/export/checks.csv?' + recentQuery()); setStatus('Saving the checks shown as CSV (see your Downloads)...'); });
  $('recentPDF').addEventListener('click', () => download('/export/checks.pdf?' + recentQuery()));
  $('reportSchedule').addEventListener('click', () => newSchedule('report', periodQuery()));
  $('detailSchedule').addEventListener('click', () => newSchedule('details', detailQuery()));
  $('incidentSchedule').addEventListener('click', () => newSchedule('incidents'));
  $('recentSchedule').addEventListener('click', () => newSchedule('checks', recentQuery()));
  if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(() => {});
}

wire();
watch();
