"use strict";

const live = document.getElementById("live");
const notice = document.getElementById("notice");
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

function say(text, problem) {
  notice.textContent = text;
  notice.classList.toggle("problem", problem);
}

if (live) {
  live.addEventListener("input", (event) => {
    if (event.target.id && "value" in event.target) {
      edited.set(event.target.id, event.target.value);
    }
  });
  live.addEventListener("submit", () => edited.clear());
}

if (live && window.EventSource) {
  const events = new EventSource("/events?page=" + encodeURIComponent(live.dataset.page) + "&query=" + encodeURIComponent(location.search.slice(1)));
  events.addEventListener("live", (event) => replaceLive(event.data));
}

if (live && notice) {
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
      say("The dashboard didn't answer: " + error.message, true);
      return;
    }
    const answer = new DOMParser().parseFromString(await response.text(), "text/html");
    const fresh = answer.getElementById("live");
    if (fresh) {
      replaceLive(fresh.innerHTML);
    }
    const told = answer.getElementById("notice");
    if (told && told.textContent.trim()) {
      say(told.textContent.trim(), !response.ok);
    } else if (!response.ok) {
      say(answer.body.textContent.trim(), true);
    } else {
      say((button && button.dataset.done) || "", false);
    }
  });
}
