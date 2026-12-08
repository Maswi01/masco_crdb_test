// Disable autocomplete globally - protect non-login password fields.
// Served as an external file so the Content-Security-Policy does not need 'unsafe-inline' for scripts.
(function () {
  var SELECTOR = 'input[type="text"], input[type="tel"], input[type="email"], input[type="password"], textarea';

  function isLoginField(input) {
    var ac = input.getAttribute('autocomplete');
    return ac === 'email' || ac === 'current-password';
  }

  function protect(input) {
    if (isLoginField(input)) return;
    input.setAttribute('autocomplete', input.type === 'password' ? 'new-password' : 'off');
    input.setAttribute('data-lpignore', 'true');
    input.setAttribute('data-form-type', 'other');
  }

  window.addEventListener('load', function () {
    document
      .querySelectorAll(SELECTOR + ', input:not([type])')
      .forEach(function (input) {
        if (isLoginField(input)) return;
        protect(input);
        // Prevent dropdown on focus for sensitive fields
        input.addEventListener(
          'focus',
          function (e) {
            e.preventDefault();
            e.target.setAttribute('autocomplete', 'off');
          },
          true
        );
      });
  });

  // Handle dynamically added inputs (React)
  var observer = new MutationObserver(function (mutations) {
    mutations.forEach(function (mutation) {
      mutation.addedNodes.forEach(function (node) {
        if (node.nodeType !== 1) return;
        if (node.matches && node.matches(SELECTOR)) protect(node);
        if (node.querySelectorAll) node.querySelectorAll(SELECTOR).forEach(protect);
      });
    });
  });

  observer.observe(document.documentElement, { childList: true, subtree: true });
})();
