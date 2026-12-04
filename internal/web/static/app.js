// Admin console helper: confirm destructive actions and auto-refresh dashboard.
document.addEventListener('click', function (e) {
  const t = e.target.closest('button[data-confirm]');
  if (t && !confirm(t.getAttribute('data-confirm'))) e.preventDefault();
});