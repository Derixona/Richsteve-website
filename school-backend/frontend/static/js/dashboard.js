document.addEventListener('DOMContentLoaded', function () {
  const sidebar = document.querySelector('.sidebar');
  const hamburger = document.querySelector('.hamburger');
  const navLinks = document.querySelectorAll('.sidebar-nav-link');

  if (sidebar && hamburger) {
    hamburger.addEventListener('click', function () {
      const isOpen = sidebar.classList.toggle('open');
      sidebar.classList.toggle('collapsed', !isOpen);
      hamburger.setAttribute('aria-expanded', String(isOpen));
    });
  }

  navLinks.forEach(function (link) {
    link.addEventListener('click', function () {
      if (window.innerWidth <= 980 && sidebar) {
        sidebar.classList.remove('active', 'open');
        sidebar.classList.add('collapsed');
        hamburger && hamburger.setAttribute('aria-expanded', 'false');
      }
    });
  });

  document.addEventListener('keydown', function (event) {
    if (event.key === 'Escape' && sidebar) {
      sidebar.classList.remove('active', 'open');
      sidebar.classList.add('collapsed');
      hamburger && hamburger.setAttribute('aria-expanded', 'false');
    }
  });

  if (window.innerWidth <= 980 && sidebar) {
    sidebar.classList.remove('active', 'open');
    sidebar.classList.add('collapsed');
    hamburger && hamburger.setAttribute('aria-expanded', 'false');
  }
});
