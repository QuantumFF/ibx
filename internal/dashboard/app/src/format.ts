function two(n: number) {
  return String(n).padStart(2, "0")
}

const second = 1000
const minute = 60 * second
const hour = 60 * minute
const day = 24 * hour

const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]

export function clock(time: string | number) {
  const t = new Date(time)
  return `${two(t.getHours())}:${two(t.getMinutes())}`
}

export function date(time: string | number) {
  const t = new Date(time)
  return `${t.getDate()} ${months[t.getMonth()]}`
}

export function when(time: string | number) {
  const t = new Date(time)
  return `${date(time)} ${t.getFullYear()}, ${clock(time)}:${two(t.getSeconds())}`
}

export function dayOf(time: string, now: number) {
  const midnight = new Date(now).setHours(0, 0, 0, 0)
  const at = Date.parse(time)
  if (at >= midnight) {
    return "Today"
  }
  if (at >= new Date(midnight - hour).setHours(0, 0, 0, 0)) {
    return "Yesterday"
  }
  const t = new Date(time)
  const weekday = t.toLocaleDateString("en-GB", { weekday: "long" })
  const year = t.getFullYear() === new Date(now).getFullYear() ? "" : ` ${t.getFullYear()}`
  return `${weekday} ${date(time)}${year}`
}

export function span(ms: number) {
  if (ms <= 0) {
    return "0 s"
  }
  if (ms < 10 * second) {
    return `${(ms / second).toFixed(1)} s`
  }
  if (ms < 59.5 * second) {
    return `${Math.round(ms / second)} s`
  }
  if (ms < hour) {
    const rounded = Math.round(ms / second) * second
    const seconds = Math.floor((rounded % minute) / second)
    return `${Math.floor(rounded / minute)} min${seconds ? ` ${seconds} s` : ""}`
  }
  if (ms < 2 * day) {
    const rounded = Math.round(ms / minute) * minute
    const minutes = Math.floor((rounded % hour) / minute)
    return `${Math.floor(rounded / hour)} h${minutes ? ` ${minutes} min` : ""}`
  }
  const hours = Math.floor((ms % day) / hour)
  return `${Math.floor(ms / day)} d${hours ? ` ${hours} h` : ""}`
}

export function roughly(ms: number) {
  return span(ms).split(" ").slice(0, 2).join(" ")
}

export function known(time?: string) {
  return time !== undefined && Date.parse(time) > 0
}

export function ago(time: string, now: number) {
  if (!known(time)) {
    return "never"
  }
  const since = now - Date.parse(time)
  if (since < minute) {
    return "just now"
  }
  if (since < hour) {
    return `${Math.floor(since / minute)} min ago`
  }
  if (since < day) {
    return `${Math.floor(since / hour)} h ago`
  }
  if (since < 7 * day) {
    return `${Math.floor(since / day)} d ago`
  }
  return date(time)
}

export function size(bytes: number) {
  const gib = bytes / 2 ** 30
  if (bytes < 2 ** 20) {
    return `${Math.ceil(bytes / 1024)} KiB`
  }
  if (gib < 1) {
    return `${Math.round(bytes / 2 ** 20)} MiB`
  }
  if (gib < 1000) {
    return `${gib < 10 ? gib.toFixed(1).replace(/\.0$/, "") : Math.round(gib)} GiB`
  }
  return `${(gib / 1024).toFixed(1).replace(/\.0$/, "")} TiB`
}

export function ended(text: string) {
  return /[.!?]$/.test(text) ? text : `${text}.`
}

export function sentence(raw: string) {
  const text = homePaths(raw).replace(
    /\bopen (\S+): permission denied/,
    "ibx isn't allowed to read `$1`",
  )
  const program = /^[a-z]+: |^ibx /.test(text)
  const said = program ? text : text.charAt(0).toUpperCase() + text.slice(1)
  return ended(said)
}

export function count(n: number, one: string, many: string) {
  return `${n.toLocaleString("en-GB")} ${n === 1 ? one : many}`
}

export function share(part: number, whole: number) {
  return whole > 0 ? Math.round((part / whole) * 100) : 0
}

export function projectName(id: string) {
  return id.replace(/-[0-9a-f]{12}$/, "")
}

export function shortPath(path: string) {
  const parts = path.split("/").filter(Boolean)
  return parts.length <= 2 ? path : parts.slice(-2).join("/")
}

function homePaths(text: string) {
  return text.replace(/(^|\s)\/(?:home|Users)\/[^/\s]+(?=\/)/g, "$1~")
}

export function homePath(path: string) {
  return path.replace(/^\/(home|Users)\/[^/]+/, "~")
}
