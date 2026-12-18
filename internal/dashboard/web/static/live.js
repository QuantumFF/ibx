"use strict";

const live = document.getElementById("live");

if (live && window.EventSource) {
  const edited = new Map();
  live.addEventListener("input", (event) => {
    if (event.target.id && "value" in event.target) {
      edited.set(event.target.id, event.target.value);
    }
  });
  live.addEventListener("submit", () => edited.clear());
  const events = new EventSource("/events?page=" + encodeURIComponent(live.dataset.page) + "&query=" + encodeURIComponent(location.search.slice(1)));
  events.addEventListener("live", (event) => {
    const focused = live.contains(document.activeElement) ? document.activeElement.id : "";
    live.innerHTML = event.data;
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
  });
}
