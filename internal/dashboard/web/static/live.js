"use strict";

const live = document.getElementById("live");
const announce = document.getElementById("announce");

function replaceLive(html) {
  const focused = live.contains(document.activeElement) ? document.activeElement.id : "";
  live.innerHTML = html;
  const again = focused && document.getElementById(focused);
  if (again) {
    again.focus();
  }
}

if (live && window.EventSource) {
  const events = new EventSource("/events?page=" + encodeURIComponent(live.dataset.page));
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
