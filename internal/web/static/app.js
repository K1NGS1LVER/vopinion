(function () {
  function bindCounter(textarea) {
    var max = parseInt(textarea.getAttribute("data-max") || "280", 10);
    var counter = document.getElementById(
      textarea.id === "compose-text" ? "compose-counter" : "reply-counter"
    );
    if (!counter) return;

    function update() {
      var left = max - textarea.value.length;
      counter.textContent = String(left);
      counter.classList.toggle("low", left < 20);
      textarea.style.height = "auto";
      textarea.style.height = textarea.scrollHeight + "px";
    }

    textarea.addEventListener("input", update);
    update();
  }

  document.addEventListener("DOMContentLoaded", function () {
    document.querySelectorAll("textarea[data-max]").forEach(bindCounter);
  });

  document.addEventListener("keydown", function (event) {
    if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
      var form = event.target.closest("form");
      if (form) {
        event.preventDefault();
        if (form.requestSubmit) form.requestSubmit();
        else form.submit();
      }
    }
  });
})();
