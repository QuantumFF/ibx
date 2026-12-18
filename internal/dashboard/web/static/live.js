"use strict";

const live = document.getElementById("live");

if (live && window.EventSource) {
  const events = new EventSource("/events?page=" + encodeURIComponent(live.dataset.page) + "&query=" + encodeURIComponent(location.search.slice(1)));
  events.addEventListener("live", (event) => {
    const focused = live.contains(document.activeElement) ? document.activeElement.id : "";
    live.innerHTML = event.data;
    const again = focused && document.getElementById(focused);
    if (again) {
      again.focus();
    }
  });
}
