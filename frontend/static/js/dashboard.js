document.addEventListener('DOMContentLoaded', function () {
  const sidebar = document.querySelector('.sidebar');
  const hamburger = document.querySelector('.hamburger');
  const navLinks = document.querySelectorAll('.sidebar-nav-link');

  // Highlight whichever sidebar link matches the current page, instead of a
  // template-hardcoded "active" class that always pointed at "Dashboard"
  // regardless of which page was actually open.
  const currentPath = window.location.pathname.replace(/\/+$/, '') || '/';
  // aria-current is the part of this a screen reader can actually hear: the
  // class is a colour, and a colour says nothing to someone who cannot see
  // it. Both are set from the same match so they cannot disagree.
  navLinks.forEach(function (link) {
    const linkPath = link.getAttribute('href');
    if (linkPath && linkPath === currentPath) {
      link.classList.add('active');
      link.setAttribute('aria-current', 'page');
    } else {
      link.classList.remove('active');
      link.removeAttribute('aria-current');
    }
  });

  function closeSidebar() {
    if (!sidebar) return;
    sidebar.classList.remove('active', 'open');
    sidebar.classList.add('collapsed');
    if (hamburger) hamburger.setAttribute('aria-expanded', 'false');
  }

  if (sidebar && hamburger) {
    // The button's relationship to the drawer, and its initial state, are set
    // from here rather than written into each page's markup.
    //
    // There are nearly forty templates behind this shell, and only one of them
    // carried aria-expanded -- so the control that opens the navigation
    // announced its state on one page and nothing on the rest, while
    // aria-controls was absent everywhere. One page's inconsistency is the
    // reason this belongs in the one script that already owns the drawer's
    // behaviour: the attribute cannot drift from the class it describes when
    // both are written by the same code.
    //
    // 'false' is the honest initial value: below 980px the drawer starts
    // closed (closeSidebar runs at the foot of this file), and at desktop
    // widths this button is not rendered at all.
    hamburger.setAttribute('aria-controls', 'sidebar');
    hamburger.setAttribute('aria-expanded', 'false');

    hamburger.addEventListener('click', function () {
      const isOpen = sidebar.classList.toggle('open');
      sidebar.classList.toggle('collapsed', !isOpen);
      hamburger.setAttribute('aria-expanded', String(isOpen));
    });
  }

  // The profile card's close control is the drawer's own way out, so people
  // who opened the menu don't have to reach back up to the hamburger.
  const profileCardClose = document.getElementById('profileCardClose');
  if (profileCardClose) {
    profileCardClose.addEventListener('click', function () {
      closeSidebar();
      if (hamburger) hamburger.focus();
    });
  }

  navLinks.forEach(function (link) {
    link.addEventListener('click', function () {
      if (window.innerWidth <= 980) {
        closeSidebar();
      }
    });
  });

  document.addEventListener('keydown', function (event) {
    // A dialog owns Escape while it is open, so the sidebar must not swallow
    // the same keypress and collapse behind the user's back.
    if (
      event.key === 'Escape' &&
      !document.querySelector('.modal, .setup-modal:not([hidden])')
    ) {
      closeSidebar();
    }
  });

  if (window.innerWidth <= 980) {
    closeSidebar();
  }
});
