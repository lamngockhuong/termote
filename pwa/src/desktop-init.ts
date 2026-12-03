// main.tsx's first import, so that it runs before any other module: imports
// are hoisted, and a request made while the modules load must already carry
// the desktop app's token. The web build keeps nothing of it.
import { installDesktop } from './utils/desktop-net'

if (import.meta.env.MODE === 'desktop') installDesktop(window)
