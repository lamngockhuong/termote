// Whether the computer kept its full power for the whole of a measurement:
// one that ran on its battery for a part of it, and was plugged in again
// before the end, was slower for that part all the same.

// Reads power() ('' or why the numbers would not compare) now, every everyMs
// and once more at the end; stop returns the first reason seen, or ''
export function watchPower(power, everyMs) {
  let seen = power()
  const timer = setInterval(() => (seen ||= power()), everyMs)
  return () => {
    clearInterval(timer)
    return (seen ||= power())
  }
}
