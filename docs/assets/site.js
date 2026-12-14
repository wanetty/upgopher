(function () {
  var toggle = document.querySelector(".nav-toggle");
  var links = document.querySelector(".nav-links");

  if (toggle && links) {
    toggle.addEventListener("click", function () {
      var open = links.classList.toggle("open");
      toggle.setAttribute("aria-expanded", String(open));
    });
  }

  var viewer = document.querySelector(".viewer");
  if (viewer && viewer.showModal) {
    var shots = Array.from(document.querySelectorAll(".shot a"));
    var current = 0;
    var full = viewer.querySelector(".viewer-full");

    function showShot(index) {
      current = (index + shots.length) % shots.length;
      var link = shots[current];
      full.href = link.href;
      full.firstElementChild.src = link.href;
      full.firstElementChild.alt = link.firstElementChild.alt;
      viewer.querySelector("#shot-title").textContent = link.nextElementSibling.firstElementChild.textContent;
      viewer.querySelector("[aria-live]").textContent = (current + 1) + " / " + shots.length;
    }

    shots.forEach(function (link, index) {
      link.addEventListener("click", function (event) {
        if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        showShot(index);
        viewer.showModal();
      });
    });
    viewer.querySelector(".previous").onclick = function () { showShot(current - 1); };
    viewer.querySelector(".next").onclick = function () { showShot(current + 1); };
    viewer.addEventListener("keydown", function (event) {
      if (event.key === "ArrowLeft") showShot(current - 1);
      if (event.key === "ArrowRight") showShot(current + 1);
    });
    viewer.addEventListener("click", function (event) {
      if (event.target !== viewer) return;
      var rect = viewer.getBoundingClientRect();
      if (event.clientX < rect.left || event.clientX > rect.right ||
          event.clientY < rect.top || event.clientY > rect.bottom) viewer.close();
    });
  }

  document.querySelectorAll(".install-tab").forEach(function (tab) {
    tab.addEventListener("click", function () {
      var target = tab.getAttribute("aria-controls");
      document.querySelectorAll(".install-tab").forEach(function (item) {
        item.setAttribute("aria-selected", String(item === tab));
      });
      document.querySelectorAll(".install-panel").forEach(function (panel) {
        panel.hidden = panel.id !== target;
      });
    });
  });
})();
