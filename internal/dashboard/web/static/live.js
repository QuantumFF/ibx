"use strict";

const live = document.getElementById("live");
const notice = document.getElementById("notice");
const state = document.getElementById("live-state");
const stateText = document.getElementById("live-text");
const edited = new Map();
const drawn = new Map();
let whole = "";

function remember(parts) {
  whole = parts.map((part) => part.outerHTML).join("");
  drawn.clear();
  for (const part of parts) {
    if (part.id) {
      drawn.set(part.id, part.outerHTML);
    }
  }
}

function sameShape(fresh, current) {
  return fresh.length === current.length && fresh.every((part, i) => part.id && part.id === current[i].id);
}

function replaceLive(html) {
  const focused = live.contains(document.activeElement) ? document.activeElement.id : "";
  const template = document.createElement("template");
  template.innerHTML = html;
  const fresh = [...template.content.children];
  const current = [...live.children];
  let replaced = [];
  const drawing = fresh.map((part) => part.outerHTML).join("");
  if (drawing === whole) {
    return;
  }
  whole = drawing;
  if (sameShape(fresh, current)) {
    fresh.forEach((part, i) => {
      if (drawn.get(part.id) !== part.outerHTML) {
        drawn.set(part.id, part.outerHTML);
        current[i].replaceWith(part);
        replaced.push(part);
      }
    });
  } else {
    remember(fresh);
    live.replaceChildren(template.content);
    replaced = [live];
  }
  for (const [id, value] of edited) {
    const field = document.getElementById(id);
    if (field && "value" in field && replaced.some((part) => part.contains(field))) {
      field.value = value;
    }
  }
  const again = focused && document.getElementById(focused);
  if (again && again !== document.activeElement) {
    again.focus();
  }
}

function say(text, problem) {
  notice.textContent = text;
  notice.classList.toggle("problem", problem);
}

function showState(name, text) {
  if (state) {
    state.hidden = false;
    state.dataset.connection = name;
    stateText.textContent = text;
  }
}

if (live) {
  remember([...live.children]);
  live.addEventListener("input", (event) => {
    if (event.target.id && "value" in event.target) {
      edited.set(event.target.id, event.target.value);
    }
  });
  live.addEventListener("submit", () => edited.clear());
}

const components = document.querySelector('meta[name="ui-components"]');
if (components) {
  for (const name of components.content.split(" ")) {
    import("/static/ui-sdk/web/" + name + ".js");
  }
}

if (live && window.EventSource) {
  const events = new EventSource("/events?page=" + encodeURIComponent(live.dataset.page) + "&query=" + encodeURIComponent(location.search.slice(1)));
  events.addEventListener("open", () => showState("on", "Live"));
  events.addEventListener("error", () => showState("lost", "Reconnecting"));
  events.addEventListener("live", (event) => {
    showState("on", "Live");
    replaceLive(event.data);
  });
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
