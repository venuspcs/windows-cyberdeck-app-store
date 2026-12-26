(function () {
  var mt = document.querySelector('meta[name="wcas-token"]');
  window.__wcasToken = mt ? mt.getAttribute("content") : "";
  var t = "system";
  try { t = localStorage.getItem("wcas-theme") || "system"; } catch (e) {}
  var dark = t === "dark" || (t === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.setAttribute("data-theme", dark ? "dark" : "light");
  document.documentElement.setAttribute("data-theme-pref", t);
})();
