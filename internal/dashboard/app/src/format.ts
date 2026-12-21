function two(n: number) {
  return String(n).padStart(2, "0")
}

export function when(time: string) {
  const t = new Date(time)
  return `${t.getFullYear()}-${two(t.getMonth() + 1)}-${two(t.getDate())} ${two(t.getHours())}:${two(t.getMinutes())}:${two(t.getSeconds())}`
}

export function clock(time: string) {
  const t = new Date(time)
  return `${two(t.getHours())}:${two(t.getMinutes())}`
}

const second = 1000
const minute = 60 * second
const hour = 60 * minute
const day = 24 * hour

export function span(ms: number) {
  if (ms <= 0) {
    return "0 s"
  }
  if (ms < 10 * second) {
    return `${(ms / second).toFixed(1)} s`
  }
  if (ms < minute) {
    return `${Math.round(ms / second)} s`
  }
  if (ms < hour) {
    const rounded = Math.round(ms / second) * second
    return `${Math.floor(rounded / minute)} min ${Math.floor((rounded % minute) / second)} s`
  }
  if (ms < 2 * day) {
    const rounded = Math.round(ms / minute) * minute
    return `${Math.floor(rounded / hour)} h ${Math.floor((rounded % hour) / minute)} min`
  }
  return `${Math.floor(ms / day)} days`
}

export function ago(time: string, now: number) {
  const at = Date.parse(time)
  if (Number.isNaN(at) || at <= 0) {
    return ""
  }
  const since = now - at
  if (since < minute) {
    return "under a minute ago"
  }
  if (since < hour) {
    return `${Math.floor(since / minute)} min ago`
  }
  if (since < 2 * day) {
    return `${Math.floor(since / hour)} h ago`
  }
  return `${Math.floor(since / day)} days ago`
}

export function size(bytes: number) {
  if (bytes < 2 ** 30) {
    return `${Math.floor(bytes / 2 ** 20)} MiB`
  }
  return `${(bytes / 2 ** 30).toFixed(1)} GiB`
}

export function signed(n: number) {
  if (n > 0) {
    return `+${n}`
  }
  if (n < 0) {
    return `−${-n}`
  }
  return "±0"
}

export function exit(code?: number) {
  return code === undefined ? "no exit code" : `exit code ${code}`
}

export function count(n: number, one: string, many: string) {
  return `${n} ${n === 1 ? one : many}`
}
