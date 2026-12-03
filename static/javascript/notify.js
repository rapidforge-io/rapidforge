// Transient notifications. Web Awesome's <wa-callout> has no closing/auto-dismiss
// (Shoelace's sl-alert did), so callouts marked data-autodismiss="<ms>" remove
// themselves, and [data-dismiss] buttons close their closest callout.
// shortcut: dismiss timers are not paused on hover, upgrade to <wa-toast> if
// notifications need stacking, hover-pause or a fixed corner position.
(function () {
  function schedule(el) {
    if (el.dataset.dismissTimer) return;
    const ms = Number(el.getAttribute('data-autodismiss')) || 4000;
    el.dataset.dismissTimer = setTimeout(() => el.remove(), ms);
  }

  function scan(node) {
    if (node.nodeType !== Node.ELEMENT_NODE) return;
    if (node.matches('[data-autodismiss]')) schedule(node);
    node.querySelectorAll('[data-autodismiss]').forEach(schedule);
  }

  document.addEventListener("DOMContentLoaded", () => scan(document.documentElement));
  new MutationObserver((mutations) => {
    for (const m of mutations) for (const n of m.addedNodes) scan(n);
  }).observe(document.documentElement, { childList: true, subtree: true });
  document.addEventListener("click", (event) => {
    const btn = event.target.closest("[data-dismiss]");
    if (btn) btn.closest("wa-callout")?.remove();
  });

  // rfNotify(message, variant, target, {timeout, icon}) — replaces sl-alert#toast().
  window.rfNotify = function (message, variant = "brand", target = document.body, options = {}) {
    const el = document.createElement("wa-callout");
    el.variant = variant;
    el.setAttribute("data-autodismiss", options.timeout || 4000);
    if (options.icon) el.innerHTML = `<wa-icon slot="icon" name="${options.icon}"></wa-icon>`;
    el.appendChild(document.createTextNode(message));
    target.appendChild(el);
    return el;
  };
})();
