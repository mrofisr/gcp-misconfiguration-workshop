// HimaDocs client behaviour. Loaded from /static, so it runs under the
// portal's CSP (script-src 'self'). No eval, no inline handlers, no
// dependencies besides the vendored htmx. Every feature here is an
// enhancement: the portal works with this file blocked.
(() => {
  'use strict';

  document.documentElement.classList.add('js');

  // Keep in step with kindByExt in view.go (TestKindTablesMatch checks it).
  const KINDS = {
    "csv": ["CSV", "sheet"],
    "tsv": ["TSV", "sheet"],
    "xls": ["XLSX", "sheet"],
    "xlsx": ["XLSX", "sheet"],
    "doc": ["DOC", "doc"],
    "docx": ["DOC", "doc"],
    "pdf": ["PDF", "pdf"],
    "ppt": ["PPT", "slides"],
    "pptx": ["PPT", "slides"],
    "png": ["PNG", "img"],
    "jpg": ["JPG", "img"],
    "jpeg": ["JPG", "img"],
    "gif": ["GIF", "img"],
    "webp": ["WEBP", "img"],
    "svg": ["SVG", "img"],
    "json": ["JSON", "data"],
    "yaml": ["YAML", "data"],
    "yml": ["YAML", "data"],
    "xml": ["XML", "data"],
    "txt": ["TXT", "text"],
    "md": ["MD", "doc"],
    "zip": ["ZIP", "zip"],
    "gz": ["ZIP", "zip"],
    "tgz": ["ZIP", "zip"],
    "tar": ["ZIP", "zip"],
  };

  const UPLOAD_LIMIT = 10 * 1024 * 1024;
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

  function kindOf(name) {
    const match = /\.([a-z0-9]+)$/i.exec(name);
    return (match && KINDS[match[1].toLowerCase()]) || ['BIN', 'bin'];
  }

  // Same output as humanSize in render.go.
  function humanSize(size) {
    const unit = 1024;
    if (size < unit) return `${size} B`;
    let div = unit;
    let exp = 0;
    for (let n = Math.floor(size / unit); n >= unit; n = Math.floor(n / unit)) {
      div *= unit;
      exp++;
    }
    return `${(size / div).toFixed(1)} ${'KMGTPE'[exp]}iB`;
  }

  // ---------- Toasts ----------

  function icon(name) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('class', 'icon');
    svg.setAttribute('aria-hidden', 'true');
    const use = document.createElementNS('http://www.w3.org/2000/svg', 'use');
    use.setAttribute('href', `#i-${name}`);
    svg.append(use);
    return svg;
  }

  function dismiss(toast) {
    if (!toast.isConnected) return;
    toast.classList.add('is-leaving');
    setTimeout(() => toast.remove(), reducedMotion.matches ? 0 : 170);
  }

  function mountToast(toast, lifetime) {
    const region = document.getElementById('toasts');
    if (!region) return;
    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'toast-close';
    close.setAttribute('aria-label', 'Dismiss message');
    close.append(icon('x'));
    close.addEventListener('click', () => dismiss(toast));
    toast.append(close);
    region.append(toast);

    let timer;
    const arm = () => {
      clearTimeout(timer);
      timer = setTimeout(() => dismiss(toast), lifetime);
    };
    const hold = () => clearTimeout(timer);
    toast.addEventListener('pointerenter', hold);
    toast.addEventListener('pointerleave', arm);
    toast.addEventListener('focusin', hold);
    toast.addEventListener('focusout', arm);
    arm();
  }

  function toast(message, isError) {
    const el = document.createElement('div');
    el.className = isError ? 'toast is-error' : 'toast';
    el.setAttribute('role', isError ? 'alert' : 'status');
    const text = document.createElement('span');
    text.textContent = message;
    el.append(text);
    mountToast(el, isError ? 9000 : 5000);
  }

  // Server flash messages render inline (that is the no-JS view); move them
  // into the toast corner.
  function adoptToasts(scope) {
    scope.querySelectorAll('[data-toast]').forEach((el) => {
      el.removeAttribute('data-toast');
      mountToast(el, 5000);
    });
  }

  // ---------- htmx: errors, focus ----------

  // htmx 2 does not swap 4xx/5xx. A handler that renders an HTML page for an
  // error (the upload form) means it to be shown; plain-text errors from
  // http.Error become a toast instead, and the page stays as it was.
  document.addEventListener('htmx:beforeSwap', (event) => {
    const xhr = event.detail.xhr;
    if (xhr.status >= 400) {
      const type = xhr.getResponseHeader('Content-Type') || '';
      if (type.startsWith('text/html')) {
        event.detail.shouldSwap = true;
        event.detail.isError = false;
      }
    }
  });

  document.addEventListener('htmx:responseError', (event) => {
    const xhr = event.detail.xhr;
    const text = (xhr.responseText || '').trim().slice(0, 240);
    toast(text || `The portal answered with status ${xhr.status}.`, true);
  });

  document.addEventListener('htmx:sendError', () => {
    toast("Can't reach the portal. Check your connection and try again.", true);
  });

  document.addEventListener('htmx:afterSettle', (event) => {
    const target = event.detail.target;
    if (target && target.id === 'main') {
      const focusTarget = target.querySelector('[data-autofocus]') || target.querySelector('h1');
      if (focusTarget) focusTarget.focus();
    }
    init(document);
  });

  document.addEventListener('htmx:historyRestore', () => init(document));

  // ---------- Keyboard: "/" focuses the file search ----------

  document.addEventListener('keydown', (event) => {
    if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey) return;
    const active = event.target;
    if (active && active.closest && active.closest('input, textarea, select, [contenteditable="true"]')) return;
    const search = document.getElementById('q');
    if (!search) return;
    event.preventDefault();
    search.focus();
    search.select();
  });

  // ---------- Sign-in: show password, Caps Lock hint ----------

  function initLogin(scope) {
    scope.querySelectorAll('form[data-login]:not([data-ready])').forEach((form) => {
      form.dataset.ready = '';
      const password = form.querySelector('#password');
      const toggle = form.querySelector('[data-password-toggle]');
      const caps = form.querySelector('[data-caps-hint]');
      if (toggle && password) {
        toggle.hidden = false;
        toggle.addEventListener('click', () => {
          const show = password.type === 'password';
          password.type = show ? 'text' : 'password';
          toggle.setAttribute('aria-pressed', String(show));
          toggle.setAttribute('aria-label', show ? 'Hide password' : 'Show password');
          password.focus();
        });
        // Never submit a visible password field: browsers would offer to
        // save it as a username.
        form.addEventListener('submit', () => {
          password.type = 'password';
        });
      }
      if (caps && password) {
        const check = (event) => {
          if (typeof event.getModifierState === 'function') {
            caps.hidden = !event.getModifierState('CapsLock');
          }
        };
        password.addEventListener('keydown', check);
        password.addEventListener('keyup', check);
        password.addEventListener('blur', () => { caps.hidden = true; });
      }
      const focus = form.querySelector('[data-autofocus]');
      if (focus) focus.focus();
    });
  }

  // ---------- Account menu: Escape and outside click close it ----------

  function closeAccount(menu, restoreFocus) {
    if (!menu.open) return;
    menu.open = false;
    if (restoreFocus) menu.querySelector('summary').focus();
  }

  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape') return;
    document.querySelectorAll('details[data-account][open]').forEach((menu) => closeAccount(menu, true));
  });

  document.addEventListener('click', (event) => {
    document.querySelectorAll('details[data-account][open]').forEach((menu) => {
      if (!menu.contains(event.target)) closeAccount(menu, false);
    });
  });

  // ---------- Upload: drop zone, size check, progress ----------

  function initUpload(scope) {
    scope.querySelectorAll('form[data-upload]:not([data-ready])').forEach((form) => {
      form.dataset.ready = '';
      const zone = form.querySelector('[data-dropzone]');
      const input = form.querySelector('input[type="file"]');
      const picked = form.querySelector('[data-picked]');
      const badge = form.querySelector('[data-picked-badge]');
      const pickedName = form.querySelector('[data-picked-name]');
      const pickedSize = form.querySelector('[data-picked-size]');
      const error = form.querySelector('#file-error');
      const submit = form.querySelector('[data-upload-submit]');
      const progress = form.querySelector('[data-progress]');

      const showError = (message) => {
        error.textContent = message;
        error.hidden = !message;
        zone.classList.toggle('has-error', Boolean(message));
        if (message) input.setAttribute('aria-invalid', 'true');
        else input.removeAttribute('aria-invalid');
      };

      ['dragenter', 'dragover'].forEach((type) => zone.addEventListener(type, (event) => {
        event.preventDefault();
        zone.classList.add('is-over');
      }));
      ['dragleave', 'dragend', 'drop'].forEach((type) => zone.addEventListener(type, () => {
        zone.classList.remove('is-over');
      }));
      zone.addEventListener('drop', (event) => {
        event.preventDefault();
        const files = event.dataTransfer && event.dataTransfer.files;
        if (!files || !files.length) return;
        input.files = files;
        input.dispatchEvent(new Event('change', { bubbles: true }));
      });

      input.addEventListener('change', () => {
        const file = input.files && input.files[0];
        progress.hidden = true;
        if (!file) {
          picked.hidden = true;
          showError('');
          submit.disabled = false;
          return;
        }
        const [label, cls] = kindOf(file.name);
        badge.textContent = label;
        badge.className = `badge k-${cls}`;
        pickedName.textContent = file.name;
        pickedSize.textContent = humanSize(file.size);
        picked.hidden = false;
        if (file.size > UPLOAD_LIMIT) {
          showError(`This file is ${humanSize(file.size)}. The limit is 10 MiB.`);
          submit.disabled = true;
        } else {
          showError('');
          submit.disabled = false;
        }
      });

      form.addEventListener('htmx:beforeRequest', () => {
        progress.value = 0;
        progress.hidden = false;
      });
      form.addEventListener('htmx:xhr:progress', (event) => {
        if (event.detail.lengthComputable && event.detail.total > 0) {
          progress.value = Math.round((event.detail.loaded / event.detail.total) * 100);
        }
      });
    });
  }

  // ---------- Delete: a real dialog instead of confirm() ----------

  document.addEventListener('htmx:confirm', (event) => {
    const elt = event.detail.elt;
    const name = elt && elt.dataset ? elt.dataset.confirmName : '';
    const dialog = document.getElementById('confirm');
    if (!event.detail.question || !name || !dialog || typeof dialog.showModal !== 'function') return;
    event.preventDefault();

    const opener = document.activeElement;
    dialog.querySelector('[data-confirm-target]').textContent = name;
    dialog.querySelector('[data-confirm-ok]').textContent = `Delete ${name}`;
    dialog.returnValue = '';
    dialog.addEventListener('close', () => {
      if (dialog.returnValue === 'confirm') {
        const row = elt.closest('tr');
        if (row) row.classList.add('is-removing');
        event.detail.issueRequest(true);
      } else if (opener && opener.isConnected) {
        opener.focus();
      }
    }, { once: true });
    dialog.showModal();
  });

  function init(scope) {
    adoptToasts(scope);
    initLogin(scope);
    initUpload(scope);
  }

  init(document);
})();
