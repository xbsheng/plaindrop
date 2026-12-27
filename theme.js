"use strict";

(() => {
  const palettes = new Set(["sea-salt", "turquoise", "apricot", "iris"]);
  const root = document.documentElement;

  function readTheme() {
    const theme = new URL(location.href).searchParams.get("theme");
    return palettes.has(theme) ? theme : "original";
  }

  function paint(theme) {
    if (theme === "original") {
      delete root.dataset.theme;
    } else {
      root.dataset.theme = theme;
    }
  }

  paint(readTheme());

  document.addEventListener("DOMContentLoaded", () => {
    const select = document.querySelector("#site-theme");
    const homeLinks = [...document.querySelectorAll(".language, .wordmark")]
      .map(link => ({ link, url: new URL(link.href) }));

    function updateLinksAndPicker() {
      const theme = readTheme();
      paint(theme);
      select.value = theme;
      for (const { link, url } of homeLinks) {
        if (theme === "original") {
          url.searchParams.delete("theme");
        } else {
          url.searchParams.set("theme", theme);
        }
        link.href = url.href;
      }
    }

    select.addEventListener("change", () => {
      const url = new URL(location.href);
      if (select.value === "original") {
        url.searchParams.delete("theme");
      } else {
        url.searchParams.set("theme", select.value);
      }
      history.replaceState(history.state, "", url);
      updateLinksAndPicker();
    });

    window.addEventListener("popstate", updateLinksAndPicker);
    updateLinksAndPicker();
    select.closest(".theme-picker").hidden = false;
  });
})();
