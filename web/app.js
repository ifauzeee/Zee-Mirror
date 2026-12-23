(() => {
  'use strict';

  const $ = id => document.getElementById(id);
  const store = sessionStorage;

  let ws = null;
  let retry = 0;
  let retryTimer = null;
  let statsTimer = null;
  let reconnectEnabled = false;
  let isSubmitting = false;
  let isLoggingIn = false;


  // UTILITIES

  const fmt = n => {
    n = Number(n) || 0;
    if (!n) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.min(Math.floor(Math.log(n) / Math.log(1024)), 4);
    return (n / 1024 ** i).toFixed(i ? 1 : 0) + ' ' + units[i];
  };

  const safeNumber = n => {
    const value = Number(n);
    return Number.isFinite(value) ? value : 0;
  };

  const el = (tag, cls, text) => {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text !== undefined) node.textContent = text;
    return node;
  };

  function icon(name) {
    const node = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    node.setAttribute('class', 'icon');
    node.setAttribute('aria-hidden', 'true');
    const use = document.createElementNS('http://www.w3.org/2000/svg', 'use');
    use.setAttribute('href', `#i-${name}`);
    node.append(use);
    return node;
  }

  function toast(message, type = 'success') {
    const node = el('div', `toast ${type}`, message);
    $('toasts').append(node);
    setTimeout(() => node.remove(), 3500);
  }

  // LANGUAGE: the page is written in Indonesian, with the English text in data-en

  const lang = localStorage.lang === 'en' ? 'en' : 'id';
  const pick = (id, en) => lang === 'en' ? en : id;

  if (lang === 'en') {
    document.documentElement.lang = 'en';
    document.querySelectorAll('[data-en]').forEach(node => { node.textContent = node.dataset.en; });
    document.querySelectorAll('[data-en-placeholder]').forEach(node => { node.placeholder = node.dataset.enPlaceholder; });
  }

  document.querySelectorAll('.lang-btn').forEach(button => {
    button.textContent = pick('EN', 'ID');
    button.title = pick('Switch to English', 'Ganti ke bahasa Indonesia');
    button.setAttribute('aria-label', button.title);
    button.onclick = () => {
      localStorage.lang = pick('en', 'id');
      location.reload();
    };
  });

  const statusNames = {
    queued: 'Menunggu',
    fetching: 'Mengambil',
    downloading: 'Mengunduh',
    processing: 'Memproses',
    zipping: 'Membuat zip',
    extracting: 'Mengekstrak',
    uploading: 'Mengunggah',
    completed: 'Selesai',
    failed: 'Gagal',
    cancelled: 'Dibatalkan'
  };

  // THEME

  function setTheme(theme) {
    document.documentElement.dataset.theme = theme;
    document.querySelector('meta[name="theme-color"]').content = theme === 'dark' ? '#141513' : '#f7f7f5';

    const button = $('themeToggle');
    button.replaceChildren(icon(theme === 'dark' ? 'sun' : 'moon'));
    button.title = theme === 'dark' ? pick('Mode terang', 'Light mode') : pick('Mode gelap', 'Dark mode');
    button.setAttribute('aria-label', button.title);
  }

  setTheme(localStorage.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));

  $('themeToggle').onclick = () => {
    localStorage.theme = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
    setTheme(localStorage.theme);
  };

  // LOGIN / LOGOUT

  function show(loggedIn) {
    $('login').hidden = loggedIn;
    $('app').hidden = !loggedIn;

  }

  function logout() {
    reconnectEnabled = false;
    clearTimeout(retryTimer);
    retryTimer = null;
    clearInterval(statsTimer);

    if (ws) {
      const old = ws;
      ws = null;
      old.onclose = null;
      old.close();
    }

    delete store.token;
    setConnection(false);
    show(false);
  }

  function setConnection(online) {
    $('statConnection').textContent = online ? 'Online' : 'Offline';
  }

  // API

  async function api(path, opt = {}) {
    const headers = {
      ...opt.headers,
      'Accept-Language': lang,
      Authorization: 'Bearer ' + store.token
    };

    if (opt.body && !headers['Content-Type']) {
      headers['Content-Type'] = 'application/json';
    }

    const res = await fetch(path, { ...opt, headers });

    if (res.status === 401) {
      logout();
      throw new Error(pick('Sesi berakhir. Silakan login kembali.', 'Your session has ended. Please log in again.'));
    }

    if (!res.ok) {
      const body = await res.json().catch(() => ({}));
      throw new Error(body.error || `HTTP ${res.status}`);
    }

    return res;
  }

  // LOGIN

  $('loginForm').onsubmit = async e => {
    e.preventDefault();

    if (isLoggingIn) return;
    isLoggingIn = true;

    const btn = $('loginBtn');
    btn.disabled = true;
    $('loginError').textContent = '';

    try {
      const res = await fetch('/api/login', {
        method: 'POST',
        headers: { 'X-API-Key': $('key').value }
      });

      if (!res.ok) throw new Error(pick('Token salah atau akses ditolak.', 'Wrong token or access denied.'));

      const data = await res.json();

      if (!data.token) throw new Error(pick('Token tidak ditemukan dalam respons.', 'The server did not send a session.'));

      store.token = data.token;
      $('key').value = '';

      start();
      toast(pick('Berhasil login.', 'Logged in.'), 'success');

    } catch (err) {
      $('loginError').textContent = err.message;
    } finally {
      isLoggingIn = false;
      btn.disabled = false;
    }
  };

  // WEBSOCKET

  function connect() {
    if (!store.token || !reconnectEnabled) return;

    clearTimeout(retryTimer);

    const token = store.token;

    const protocol = location.protocol === 'https:' ? 'wss' : 'ws';

    const socket = new WebSocket(`${protocol}://${location.host}/api/ws`);

    ws = socket;

    socket.onopen = () => {
      if (ws !== socket) return;

      socket.send(token);
    };

    socket.onmessage = e => {
      if (ws !== socket) return;

      // The server only sends data once it has accepted the token.
      retry = 0;
      setConnection(true);

      try {
        const m = JSON.parse(e.data);

        if (m.type === 'update') {
          renderTasks(m.data.tasks);
          renderSys(m.data.system);
        }
      } catch (err) {
        console.error('Invalid WebSocket message:', err);
      }
    };

    socket.onerror = () => {
      // onclose connects again.
    };

    socket.onclose = e => {
      if (ws !== socket) return;

      ws = null;
      setConnection(false);
      if (!cards.size) showNotice(pick('Gagal memuat', 'Could not load'), pick('Mencoba menghubungkan lagi.', 'Trying to connect again.'));

      if (e.code === 1008) {
        logout();
        toast(pick('Sesi berakhir. Silakan login kembali.', 'Your session has ended. Please log in again.'), 'error');
        return;
      }

      if (!store.token || !reconnectEnabled) return;

      const delay = Math.min(30000, 1000 * 2 ** retry++);

      retryTimer = setTimeout(connect, delay);
    };
  }

  // TASKS

  const cards = new Map(); // task ID -> card and the parts that change

  function showNotice(title, text) {
    const empty = el('div', 'empty-state');
    const emptyIcon = el('div', 'empty-icon');
    emptyIcon.append(icon('inbox'));
    empty.append(
      emptyIcon,
      el('div', 'empty-title', title),
      el('div', 'empty-desc', text)
    );
    $('tasks').replaceChildren(empty);
  }

  function newCard(id) {
    const c = {
      card: el('article', 'task-card'),
      name: el('div', 'task-name'),
      url: el('div', 'task-url'),
      badge: el('span'),
      size: el('span'),
      percent: el('strong'),
      track: el('div', 'progress-track'),
      fill: el('div', 'progress-fill'),
      speed: el('span', 'task-speed'),
      cancel: el('button', 'cancel-btn', pick('Batal', 'Cancel'))
    };

    const top = el('div', 'task-top');
    const info = el('div', 'task-info');
    info.append(c.name, c.url);
    top.append(info, c.badge);

    const progress = el('div', 'progress-area');
    const progressInfo = el('div', 'progress-info');
    progressInfo.append(c.size, c.percent);
    c.track.setAttribute('role', 'progressbar');
    c.track.setAttribute('aria-valuemin', '0');
    c.track.setAttribute('aria-valuemax', '100');
    c.track.append(c.fill);
    progress.append(progressInfo, c.track);

    const footer = el('div', 'task-footer');
    c.cancel.type = 'button';
    c.cancel.onclick = async () => {
      if (!confirm(`${pick('Batalkan', 'Cancel')} "${c.name.textContent}"?`)) return;
      c.cancel.disabled = true;

      try {
        await api('/api/tasks?id=' + encodeURIComponent(id), { method: 'DELETE' });
        toast(pick('Task dibatalkan.', 'Task cancelled.'));
      } catch (err) {
        toast(err.message, 'error');
        c.cancel.disabled = false;
      }
    };
    footer.append(c.speed, c.cancel);

    c.card.append(top, progress, footer);
    return c;
  }

  function updateCard(c, t) {
    const total = safeNumber(t.totalSize);
    const done = safeNumber(
      t.status === 'uploading' ? t.uploadedSize : t.downloadedSize
    );
    const percentage = total > 0
      ? Math.min(100, Math.max(0, done / total * 100))
      : 0;
    const status = String(t.status || 'unknown');
    const name = t.fileName || t.url || pick('File tanpa nama', 'Unknown file');

    c.name.textContent = name;
    c.url.textContent = t.url || '';
    c.badge.textContent = pick(statusNames[status], '') || status;
    c.badge.className = 'status ' + status.toLowerCase();
    c.size.textContent = `${fmt(done)} / ${fmt(total)}`;
    c.percent.textContent = `${percentage.toFixed(1)}%`;
    c.fill.style.width = percentage + '%';
    c.track.setAttribute('aria-valuenow', percentage.toFixed(0));
    c.track.setAttribute('aria-label', name);
    c.speed.textContent = `${fmt(t.speed)}/s`;
    c.cancel.setAttribute('aria-label', pick('Batalkan ', 'Cancel ') + name);
  }

  // Cards stay in place between updates, so a click or keyboard focus on "Batal" is not lost.
  function renderTasks(tasks) {
    const list = Array.isArray(tasks) ? tasks : [];
    const box = $('tasks');

    $('taskCount').textContent = `${list.length} ${pick('Task', 'Tasks')}`;
    $('statActive').textContent = list.length;

    const ids = new Set(list.map(t => t.id));
    for (const [id, c] of cards) {
      if (!ids.has(id)) {
        c.card.remove();
        cards.delete(id);
      }
    }

    if (!list.length) {
      showNotice(pick('Belum ada aktivitas', 'Nothing running'), pick('Task mirror akan muncul di sini.', 'Mirror tasks will show up here.'));
      return;
    }
    box.querySelector('.empty-state')?.remove();

    for (const t of list) {
      let c = cards.get(t.id);
      if (!c) {
        c = newCard(t.id);
        cards.set(t.id, c);
        box.append(c.card); // tasks arrive oldest first
      }
      updateCard(c, t);
    }
  }

  // SYSTEM MONITOR

  function renderSys(s) {
    if (!s) return;

    const metrics = [
      ['cpu', s.cpu],
      ['ram', s.ram],
      ['disk', s.disk]
    ];

    for (const [name, raw] of metrics) {
      const value = Math.min(100, Math.max(0, safeNumber(raw)));

      $(`${name}Value`).textContent = value.toFixed(0) + '%';
      $(`${name}Bar`).style.width = value + '%';
      $(`${name}Track`).setAttribute('aria-valuenow', value.toFixed(0));
    }
  }

  // STATISTICS

  async function loadStats() {
    try {
      const s = await (await api('/api/stats')).json();

      $('statTotal').textContent = safeNumber(s.total_tasks);
      $('statTotal').parentElement.querySelector('.stat-note').textContent =
        `${safeNumber(s.completed_tasks)} ${pick('selesai', 'completed')} · ${safeNumber(s.failed_tasks)} ${pick('gagal', 'failed')} · ${fmt(s.total_bandwidth)}`;

    } catch (err) {
      $('statTotal').parentElement.querySelector('.stat-note').textContent = pick('Gagal memuat statistik', 'Could not load the statistics');
    }
  }

  // ADD MIRROR

  $('addForm').onsubmit = async e => {
    e.preventDefault();

    if (isSubmitting) return;

    const input = $('url');
    const btn = $('mirrorBtn');
    const url = input.value.trim();

    if (!url) return;

    isSubmitting = true;
    btn.disabled = true;

    try {
      await api('/api/tasks', {
        method: 'POST',
        body: JSON.stringify({ url })
      });

      input.value = '';
      toast(pick('Mirror berhasil ditambahkan.', 'Mirror added.'));

    } catch (err) {
      toast(err.message, 'error');
    } finally {
      isSubmitting = false;
      btn.disabled = false;
    }
  };

  // DATE

  function updateDate() {
    $('dateLabel').textContent = new Intl.DateTimeFormat(pick('id-ID', 'en-GB'), {
      weekday: 'long',
      day: 'numeric',
      month: 'long',
      year: 'numeric'
    }).format(new Date());

    $('year').textContent = new Date().getFullYear();
  }

  // START

  function start() {
    reconnectEnabled = true;
    retry = 0;

    show(true);
    updateDate();
    setConnection(false);

    cards.clear();
    showNotice(pick('Memuat...', 'Loading...'), pick('Menunggu data dari server.', 'Waiting for data from the server.'));
    loadStats();
    clearInterval(statsTimer);
    statsTimer = setInterval(loadStats, 60000);
    connect();
  }

  $('logout').onclick = logout;

  // INITIALIZATION

  updateDate();

  if (store.token) {
    start();
  } else {
    show(false);
  }

})();
