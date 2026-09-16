document.addEventListener('DOMContentLoaded', function () {
  const sidebar = document.querySelector('.sidebar');
  const hamburger = document.querySelector('.hamburger');
  const navLinks = document.querySelectorAll('.sidebar-nav-link');

  // Highlight whichever sidebar link matches the current page, instead of a
  // template-hardcoded "active" class that always pointed at "Dashboard"
  // regardless of which page was actually open.
  const currentPath = window.location.pathname.replace(/\/+$/, '') || '/';
  navLinks.forEach(function (link) {
    const linkPath = link.getAttribute('href');
    if (linkPath && linkPath === currentPath) {
      link.classList.add('active');
    } else {
      link.classList.remove('active');
    }
  });

  function closeSidebar() {
    if (!sidebar) return;
    sidebar.classList.remove('active', 'open');
    sidebar.classList.add('collapsed');
    if (hamburger) hamburger.setAttribute('aria-expanded', 'false');
  }

  if (sidebar && hamburger) {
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
