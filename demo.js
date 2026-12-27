"use strict";

const source = document.querySelector("#source");
const result = document.querySelector("#result");
const status = document.querySelector("#status");
const strip = document.querySelector("#strip");
const reset = document.querySelector("#reset");

function clearResult() {
  result.textContent = result.dataset.empty;
  result.classList.add("empty");
  reset.disabled = true;
}

strip.addEventListener("click", () => {
  result.textContent = source.innerText;
  result.classList.remove("empty");
  reset.disabled = false;
  status.textContent = result.dataset.ready;
});

reset.addEventListener("click", () => {
  strip.focus();
  clearResult();
  status.textContent = result.dataset.reset;
});

clearResult();
document.querySelector(".demo-actions").hidden = false;
