function two(n: number) {
  return String(n).padStart(2, "0")
}

export function when(time: string) {
  const t = new Date(time)
  return `${t.getFullYear()}-${two(t.getMonth() + 1)}-${two(t.getDate())} ${two(t.getHours())}:${two(t.getMinutes())}:${two(t.getSeconds())}`
}
