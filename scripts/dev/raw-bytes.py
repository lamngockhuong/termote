#!/usr/bin/env python3
"""Print every byte the terminal sends, one read per line, for testing keyboard input
(docs/android-device-testing.md). Run it in the pane under test; Ctrl+] quits.

A DEL is b'\\x7f', Enter b'\\r', a Vietnamese letter its UTF-8 bytes (b'\\xc3\\xaa' is "ê").
"""
import os
import sys
import termios
import tty

fd = sys.stdin.fileno()
old = termios.tcgetattr(fd)
tty.setraw(fd)
try:
    os.write(1, b"raw-bytes ready (Ctrl+] quits)\r\n")
    while True:
        data = os.read(fd, 1024)
        # A read can hold several keys: print what came before Ctrl+], then stop.
        data, quit_key, _ = data.partition(b"\x1d")
        if data:
            os.write(1, (repr(data) + "\r\n").encode())
        if quit_key:
            break
finally:
    termios.tcsetattr(fd, termios.TCSADRAIN, old)
