// Apply saved theme immediately (loaded in <head>) to prevent flash of wrong theme.
(function () {
    function readTheme() {
        try { return localStorage.getItem('theme-mode'); } catch (_) { return null; }
    }
    function saveTheme(mode) {
        try { localStorage.setItem('theme-mode', mode); } catch (_) {}
    }
    function effectiveTheme() {
        var attr = document.documentElement.getAttribute('data-theme');
        if (attr === 'dark' || attr === 'light') return attr;
        return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
    }
    function syncToggleA11y() {
        var btn = document.querySelector('.theme-toggle');
        if (!btn) return;
        btn.setAttribute('aria-pressed', effectiveTheme() === 'dark' ? 'true' : 'false');
    }

    var saved = readTheme();
    if (saved) {
        document.documentElement.setAttribute('data-theme', saved);
    }

    function toggleTheme() {
        var next = effectiveTheme() === 'dark' ? 'light' : 'dark';
        document.documentElement.setAttribute('data-theme', next);
        saveTheme(next);
        syncToggleA11y();
    }

    function closeDropdowns(except) {
        document.querySelectorAll('details.nav-dropdown[open]').forEach(function (d) {
            if (d !== except) d.removeAttribute('open');
        });
    }

    document.addEventListener('DOMContentLoaded', function () {
        syncToggleA11y();
        var btn = document.querySelector('.theme-toggle');
        if (btn) btn.addEventListener('click', toggleTheme);
    });

    document.addEventListener('click', function (e) {
        closeDropdowns(e.target.closest('details.nav-dropdown'));
    });

    document.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') closeDropdowns(null);
    });
})();
