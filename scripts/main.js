/* Shared UI behavior for vmx.aly.run (LP and /docs/) */
(function () {
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const liveStatus = document.getElementById("live-status");

  /* Theme toggle (auto-syncs with OS prefers-color-scheme; overrides only when diverging) */
  const themeToggle = document.querySelector(".theme-toggle");
  const lightQuery = window.matchMedia("(prefers-color-scheme: light)");

  function getEffectiveTheme() {
    const attr = document.documentElement.getAttribute("data-theme");
    if (attr === "light" || attr === "dark") return attr;
    return lightQuery.matches ? "light" : "dark";
  }

  function syncThemeButton() {
    if (!themeToggle) return;
    const next = getEffectiveTheme() === "light" ? "dark" : "light";
    themeToggle.setAttribute("aria-label", "Switch to " + next + " theme");
    themeToggle.setAttribute("title", "Switch to " + next + " theme");
  }

  if (themeToggle) {
    syncThemeButton();
    themeToggle.addEventListener("click", () => {
      const next = getEffectiveTheme() === "light" ? "dark" : "light";
      const osTheme = lightQuery.matches ? "light" : "dark";
      if (next === osTheme) {
        document.documentElement.removeAttribute("data-theme");
        try { localStorage.removeItem("vmx-theme"); } catch (_) {}
      } else {
        document.documentElement.setAttribute("data-theme", next);
        try { localStorage.setItem("vmx-theme", next); } catch (_) {}
      }
      syncThemeButton();
      if (liveStatus) liveStatus.textContent = "Switched to " + next + " theme.";
    });
    lightQuery.addEventListener("change", syncThemeButton);
  }

  /* Copy to clipboard */
  const copyIcon = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>';
  const checkIcon = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"/></svg>';

  async function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return;
    }
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    document.execCommand("copy");
    document.body.removeChild(ta);
  }

  document.querySelectorAll("[data-copy]").forEach((btn) => {
    let timer = null;
    btn.addEventListener("click", async () => {
      const text = btn.getAttribute("data-copy");
      if (!text) return;
      try {
        await copyText(text);
        btn.classList.add("is-copied");
        btn.innerHTML = checkIcon + '<span class="copy-label">Copied</span>';
        if (liveStatus) liveStatus.textContent = "Copied to clipboard.";
        if (timer) clearTimeout(timer);
        timer = setTimeout(() => {
          btn.classList.remove("is-copied");
          btn.innerHTML = copyIcon + '<span class="copy-label">Copy</span>';
        }, 1800);
      } catch (_) {
        if (liveStatus) liveStatus.textContent = "Copy failed. Select the command manually.";
      }
    });
  });

  /* ARIA keyboard-accessible tabs (scoped per tablist) */
  document.querySelectorAll('[role="tablist"]').forEach((tablist) => {
    const tabs = Array.from(tablist.querySelectorAll('[role="tab"]'));
    function activateTab(nextTab, focus) {
      tabs.forEach((tab) => {
        const selected = tab === nextTab;
        tab.setAttribute("aria-selected", String(selected));
        tab.tabIndex = selected ? 0 : -1;
        const panelId = tab.getAttribute("aria-controls");
        const panel = panelId ? document.getElementById(panelId) : null;
        if (panel) panel.hidden = !selected;
      });
      if (focus) nextTab.focus();
    }
    tabs.forEach((tab, idx) => {
      tab.addEventListener("click", () => activateTab(tab, false));
      tab.addEventListener("keydown", (e) => {
        let nextIdx = null;
        if (e.key === "ArrowRight") nextIdx = (idx + 1) % tabs.length;
        if (e.key === "ArrowLeft") nextIdx = (idx - 1 + tabs.length) % tabs.length;
        if (e.key === "Home") nextIdx = 0;
        if (e.key === "End") nextIdx = tabs.length - 1;
        if (nextIdx !== null) {
          e.preventDefault();
          activateTab(tabs[nextIdx], true);
        }
      });
    });
  });

  /* Mobile menu */
  const menuBtn = document.querySelector(".menu-toggle");
  const mobileMenu = document.getElementById("mobile-menu");
  function setMenuOpen(open) {
    if (!menuBtn || !mobileMenu) return;
    menuBtn.setAttribute("aria-expanded", String(open));
    mobileMenu.setAttribute("aria-hidden", String(!open));
    mobileMenu.classList.toggle("is-open", open);
    document.body.style.overflow = open ? "hidden" : "";
  }
  if (menuBtn && mobileMenu) {
    menuBtn.addEventListener("click", () => setMenuOpen(menuBtn.getAttribute("aria-expanded") !== "true"));
    mobileMenu.querySelectorAll("a").forEach((link) => link.addEventListener("click", () => setMenuOpen(false)));
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && mobileMenu.classList.contains("is-open")) {
        setMenuOpen(false);
        menuBtn.focus();
      }
    });
  }

  /* Scroll reveals (LP) */
  const revealBlocks = document.querySelectorAll(".reveal-block");
  if (revealBlocks.length) {
    if (reducedMotion || !("IntersectionObserver" in window)) {
      revealBlocks.forEach((el) => el.classList.add("is-visible"));
    } else {
      const io = new IntersectionObserver((entries) => {
        entries.forEach((entry) => {
          if (entry.isIntersecting) {
            entry.target.classList.add("is-visible");
            io.unobserve(entry.target);
          }
        });
      }, { threshold: 0.12 });
      revealBlocks.forEach((el) => io.observe(el));
    }
  }

  /* Word-by-word tagline reveal (LP) */
  const taglineEl = document.getElementById("tagline-reveal");
  if (taglineEl && !reducedMotion) {
    const words = taglineEl.textContent.trim().split(/\s+/);
    taglineEl.innerHTML = words.map((w) => '<span class="reveal-word">' + w + "</span>").join(" ");
    const spans = taglineEl.querySelectorAll(".reveal-word");
    const updateWords = () => {
      const rect = taglineEl.getBoundingClientRect();
      const progress = Math.min(1, Math.max(0, (window.innerHeight * 0.85 - rect.top) / (window.innerHeight * 0.45)));
      const count = Math.ceil(progress * spans.length);
      spans.forEach((s, i) => s.classList.toggle("is-lit", i < count));
    };
    window.addEventListener("scroll", updateWords, { passive: true });
    updateWords();
  }
})();

// Preserve current #section hash when switching language across any route
(function () {
  var links = document.querySelectorAll('[data-lang-switch]');
  links.forEach(function (link) {
    link.addEventListener('click', function (e) {
      var hash = window.location.hash;
      if (hash && hash.length > 1) {
        e.preventDefault();
        window.location.href = link.getAttribute('href') + hash;
      }
    });
  });
})();
