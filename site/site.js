(function () {
  var root = document.documentElement;
  var metaTheme = document.getElementById('meta-theme');
  var themeBtn = document.getElementById('theme-toggle');

  function setTheme(theme) {
    root.dataset.theme = theme;
    if (metaTheme) metaTheme.setAttribute('content', theme === 'dark' ? '#07090e' : '#f8f9fc');
    if (themeBtn) {
      var label = theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme';
      themeBtn.setAttribute('aria-label', label);
      themeBtn.setAttribute('title', label);
    }
  }

  setTheme(root.dataset.theme === 'dark' ? 'dark' : 'light');

  if (themeBtn) {
    themeBtn.addEventListener('click', function () {
      var next = root.dataset.theme === 'dark' ? 'light' : 'dark';
      setTheme(next);
      try { localStorage.setItem('theme', next); } catch (e) {}
    });
  }

  var menuBtn = document.getElementById('menu-toggle');
  var mobileNav = document.getElementById('mobile-nav');
  if (menuBtn && mobileNav) {
    var setMenu = function (open) {
      mobileNav.hidden = !open;
      menuBtn.setAttribute('aria-expanded', String(open));
      menuBtn.setAttribute('aria-label', open ? 'Close menu' : 'Open menu');
    };
    menuBtn.addEventListener('click', function () { setMenu(mobileNav.hidden); });
    mobileNav.addEventListener('click', function (e) { if (e.target.closest('a')) setMenu(false); });
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && !mobileNav.hidden) { setMenu(false); menuBtn.focus(); }
    });
    if (window.matchMedia) {
      var mq = window.matchMedia('(min-width: 961px)');
      if (mq.addEventListener) mq.addEventListener('change', function (e) { if (e.matches) setMenu(false); });
    }
  }

  var navLinks = Array.prototype.slice.call(document.querySelectorAll('[data-nav-link]'));
  if ('IntersectionObserver' in window && navLinks.length) {
    var byId = {};
    navLinks.forEach(function (a) { byId[a.getAttribute('href').slice(1)] = a; });
    var observed = Object.keys(byId).map(function (id) { return document.getElementById(id); }).filter(Boolean);
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) return;
        navLinks.forEach(function (a) { a.removeAttribute('aria-current'); });
        var active = byId[entry.target.id];
        if (active) active.setAttribute('aria-current', 'true');
      });
    }, { rootMargin: '-30% 0px -60% 0px', threshold: 0 });
    observed.forEach(function (s) { io.observe(s); });
  }

  var live = document.getElementById('live');
  var liveTimer;
  function announce(msg) {
    if (!live) return;
    live.textContent = '';
    clearTimeout(liveTimer);
    liveTimer = setTimeout(function () { live.textContent = msg; }, 30);
  }

  function copyText(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(text).then(function () { return true; }, function () { return legacyCopy(text); });
    }
    return Promise.resolve(legacyCopy(text));
  }
  function legacyCopy(text) {
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    var ok = false;
    try { ok = document.execCommand('copy'); } catch (e) {}
    ta.remove();
    return ok;
  }

  document.addEventListener('click', function (e) {
    var btn = e.target.closest('button[data-copy], button[data-copy-target]');
    if (!btn) return;
    var text = btn.dataset.copy;
    if (text == null && btn.dataset.copyTarget) {
      var source = document.querySelector(btn.dataset.copyTarget);
      text = source ? source.textContent : '';
    }
    copyText(text || '').then(function (ok) {
      if (!ok) { announce('Copy failed'); return; }
      btn.classList.add('copied');
      var label = btn.querySelector('.copy-text');
      var prev = label ? label.textContent : null;
      if (label) label.textContent = 'Copied';
      announce('Copied to clipboard');
      clearTimeout(btn._copyTimer);
      btn._copyTimer = setTimeout(function () {
        btn.classList.remove('copied');
        if (label && prev != null) label.textContent = prev;
      }, 1600);
    });
  });

  var tablist = document.querySelector('[role="tablist"]');
  if (tablist) {
    var tabs = Array.prototype.slice.call(tablist.querySelectorAll('[role="tab"]'));
    var select = function (tab, focus) {
      tabs.forEach(function (t) {
        var on = t === tab;
        t.setAttribute('aria-selected', String(on));
        t.tabIndex = on ? 0 : -1;
        var panel = document.getElementById(t.getAttribute('aria-controls'));
        if (panel) panel.hidden = !on;
      });
      if (focus) tab.focus();
    };
    tabs.forEach(function (tab, index) {
      tab.addEventListener('click', function () { select(tab); });
      tab.addEventListener('keydown', function (e) {
        var next = null;
        if (e.key === 'ArrowRight') next = (index + 1) % tabs.length;
        if (e.key === 'ArrowLeft') next = (index - 1 + tabs.length) % tabs.length;
        if (e.key === 'Home') next = 0;
        if (e.key === 'End') next = tabs.length - 1;
        if (next == null) return;
        e.preventDefault();
        select(tabs[next], true);
      });
    });
    var initial = tabs.filter(function (t) { return t.getAttribute('aria-selected') === 'true'; })[0] || tabs[0];
    select(initial);
  }

  var search = document.getElementById('search');
  var chips = Array.prototype.slice.call(document.querySelectorAll('[data-filter]'));
  var cards = Array.prototype.slice.call(document.querySelectorAll('[data-card]'));
  var sections = Array.prototype.slice.call(document.querySelectorAll('[data-section]'));
  var empty = document.getElementById('empty');
  var emptyQ = document.getElementById('empty-q');
  var resultCount = document.getElementById('result-count');
  var clearBtn = document.getElementById('clear-filters');
  var filter = 'all';
  var totalCards = cards.length;

  function syncChips() {
    chips.forEach(function (chip) {
      chip.setAttribute('aria-pressed', String(chip.dataset.filter === filter));
    });
  }

  function apply() {
    var q = search ? search.value.trim().toLowerCase() : '';
    var terms = q.split(/\s+/).filter(Boolean);
    var shown = 0;
    var byKind = {};
    var matched = {};
    cards.forEach(function (card) {
      var kind = card.dataset.kind;
      var hay = card.dataset.search || '';
      var okText = terms.every(function (t) { return hay.indexOf(t) !== -1; });
      if (okText) matched[kind] = (matched[kind] || 0) + 1;
      var show = (filter === 'all' || filter === kind) && okText;
      card.hidden = !show;
      if (show) {
        shown++;
        byKind[kind] = (byKind[kind] || 0) + 1;
      }
    });
    sections.forEach(function (sec) {
      var n = byKind[sec.dataset.section] || 0;
      var count = sec.querySelector('[data-count]');
      if (count) count.textContent = String(n);
      sec.hidden = n === 0;
    });
    chips.forEach(function (chip) {
      var f = chip.dataset.filter;
      var n = f === 'all'
        ? Object.keys(matched).reduce(function (sum, k) { return sum + matched[k]; }, 0)
        : (matched[f] || 0);
      var count = chip.querySelector('[data-chip-count]');
      if (count) count.textContent = String(n);
    });
    if (empty) empty.hidden = shown > 0;
    if (emptyQ) emptyQ.textContent = q;
    if (resultCount) {
      resultCount.textContent = (shown === totalCards && filter === 'all' && !q)
        ? totalCards + ' items'
        : shown + ' of ' + totalCards;
    }
  }

  function resetFilters() {
    filter = 'all';
    if (search) search.value = '';
    syncChips();
    apply();
  }

  chips.forEach(function (chip) {
    chip.addEventListener('click', function () {
      filter = chip.dataset.filter;
      syncChips();
      apply();
    });
  });

  if (search) {
    search.addEventListener('input', apply);
    search.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') {
        if (search.value) { search.value = ''; apply(); }
        else search.blur();
      }
    });
  }

  if (clearBtn) {
    clearBtn.addEventListener('click', function () {
      resetFilters();
      if (search) search.focus();
    });
  }

  document.addEventListener('click', function (e) {
    var link = e.target.closest('a[href^="#"]');
    if (!link) return;
    var id = link.getAttribute('href').slice(1);
    var target = id && document.getElementById(id);
    if (target && target.hidden) {
      resetFilters();
    }
  });

  document.addEventListener('keydown', function (e) {
    if (e.key !== '/' || e.metaKey || e.ctrlKey || e.altKey) return;
    var el = document.activeElement;
    if (el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.isContentEditable)) return;
    if (!search) return;
    e.preventDefault();
    search.focus();
  });

  apply();
})();
