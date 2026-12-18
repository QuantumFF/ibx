"use strict";

const live = document.getElementById("live");
const announce = document.getElementById("announce");
const edited = new Map();

function replaceLive(html) {
  const focused = live.contains(document.activeElement) ? document.activeElement.id : "";
  live.innerHTML = html;
  for (const [id, value] of edited) {
    const field = document.getElementById(id);
    if (field && "value" in field) {
      field.value = value;
    }
  }
  const again = focused && document.getElementById(focused);
  if (again) {
    again.focus();
  }
}

if (live && window.EventSource) {
  live.addEventListener("input", (event) => {
    if (event.target.id && "value" in event.target) {
      edited.set(event.target.id, event.target.value);
    }
  });
  live.addEventListener("submit", () => edited.clear());
  const events = new EventSource("/events?page=" + encodeURIComponent(live.dataset.page) + "&query=" + encodeURIComponent(location.search.slice(1)));
  events.addEventListener("live", (event) => replaceLive(event.data));
}

if (live && announce) {
  live.addEventListener("submit", async (event) => {
    const form = event.target;
    if (!form.matches("form[data-in-place]")) {
      return;
    }
    event.preventDefault();
    const button = event.submitter;
    let response;
    try {
      response = await fetch(form.action, { method: "POST", body: new URLSearchParams(new FormData(form, button)) });
    } catch (error) {
      announce.textContent = "The dashboard didn't answer: " + error.message;
      return;
    }
    const text = await response.text();
    if (!response.ok) {
      announce.textContent = text.trim();
      return;
    }
    const fresh = new DOMParser().parseFromString(text, "text/html").getElementById("live");
    if (fresh) {
      replaceLive(fresh.innerHTML);
    }
    announce.textContent = (button && button.dataset.done) || "";
  });
}
