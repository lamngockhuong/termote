"""macOS side of the performance measurement (docs/performance-measurement.md):
scripts/perf/host-unix.mjs runs it with /usr/bin/python3. It only reads your
own processes; no root is needed.

  list                 one JSON array: each process of yours, with its PID, parent,
                       start (microseconds), the PID macOS holds responsible for it
                       (for a WebKit helper, the app it works for), CPU seconds,
                       physical footprint and resident size (bytes), its program's
                       name and, for Termote and Chrome only, its arguments
  exec <file> [arg...] becomes that program, responsible for itself (started from a
                       terminal, the terminal's app would be, and so would it for the
                       WebKit helpers the program starts)
"""

import ctypes
import json
import os
import re
import sys

lib = ctypes.CDLL("/usr/lib/libSystem.B.dylib", use_errno=True)

PROC_PIDTBSDINFO = 3
RUSAGE_INFO_V4 = 4
CTL_KERN, KERN_PROCARGS2 = 1, 49
POSIX_SPAWN_SETEXEC = 0x40


class BsdInfo(ctypes.Structure):
    _fields_ = [
        ("flags", ctypes.c_uint32), ("status", ctypes.c_uint32), ("xstatus", ctypes.c_uint32),
        ("pid", ctypes.c_uint32), ("ppid", ctypes.c_uint32), ("uid", ctypes.c_uint32),
        ("gid", ctypes.c_uint32), ("ruid", ctypes.c_uint32), ("rgid", ctypes.c_uint32),
        ("svuid", ctypes.c_uint32), ("svgid", ctypes.c_uint32), ("rfu", ctypes.c_uint32),
        ("comm", ctypes.c_char * 16), ("name", ctypes.c_char * 32), ("nfiles", ctypes.c_uint32),
        ("pgid", ctypes.c_uint32), ("pjobc", ctypes.c_uint32), ("tdev", ctypes.c_uint32),
        ("tpgid", ctypes.c_uint32), ("nice", ctypes.c_int32),
        ("start_sec", ctypes.c_uint64), ("start_usec", ctypes.c_uint64),
    ]


class Rusage(ctypes.Structure):
    # The first fields of rusage_info_v4; rest is larger than what follows
    _fields_ = [
        ("uuid", ctypes.c_uint8 * 16), ("user", ctypes.c_uint64), ("system", ctypes.c_uint64),
        ("pkg_idle", ctypes.c_uint64), ("interrupt", ctypes.c_uint64), ("pageins", ctypes.c_uint64),
        ("wired", ctypes.c_uint64), ("resident", ctypes.c_uint64), ("footprint", ctypes.c_uint64),
        ("rest", ctypes.c_uint64 * 40),
    ]


class Timebase(ctypes.Structure):
    _fields_ = [("numer", ctypes.c_uint32), ("denom", ctypes.c_uint32)]


def arguments(pid):
    mib = (ctypes.c_int * 3)(CTL_KERN, KERN_PROCARGS2, pid)
    size = ctypes.c_size_t(1 << 20)
    buf = ctypes.create_string_buffer(size.value)
    if lib.sysctl(mib, 3, buf, ctypes.byref(size), None, 0):
        return []
    raw = buf.raw[: size.value]
    argc = int.from_bytes(raw[:4], sys.byteorder)
    # The program's path, padding, then the arguments; what follows them (the
    # environment) is never looked at
    rest = raw[4:].split(b"\0", 1)[1].lstrip(b"\0")
    return [a.decode("utf-8", "replace") for a in rest.split(b"\0", argc)[:argc]]


def processes():
    tb = Timebase()
    lib.mach_timebase_info(ctypes.byref(tb))
    to_sec = tb.numer / tb.denom / 1e9
    pids = (ctypes.c_int * 20000)()
    count = lib.proc_listallpids(pids, ctypes.sizeof(pids))
    out = []
    for pid in pids[:count]:
        b = BsdInfo()
        size = ctypes.sizeof(b)
        if lib.proc_pidinfo(pid, PROC_PIDTBSDINFO, ctypes.c_uint64(0), ctypes.byref(b), size) != size:
            continue
        r = Rusage()
        if b.uid != os.getuid() or lib.proc_pid_rusage(pid, RUSAGE_INFO_V4, ctypes.byref(r)):
            continue
        path = ctypes.create_string_buffer(4096)
        lib.proc_pidpath(pid, path, 4096)
        name = os.path.basename((path.value or b.comm).decode("utf-8", "replace"))
        out.append({
            "pid": pid,
            "ppid": b.ppid,
            "start": b.start_sec * 1000000 + b.start_usec,
            "responsible": lib.responsibility_get_pid_responsible_for_pid(pid),
            "cpu": (r.user + r.system) * to_sec,
            "private": r.footprint,
            "rss": r.resident,
            "name": name,
            "args": arguments(pid) if re.search("termote|chrom", name, re.I) else [],
        })
    return out


def become(argv):
    attr = ctypes.c_void_p()
    lib.posix_spawnattr_init(ctypes.byref(attr))
    lib.posix_spawnattr_setflags(ctypes.byref(attr), ctypes.c_short(POSIX_SPAWN_SETEXEC))
    lib.responsibility_spawnattrs_setdisclaim(ctypes.byref(attr), 1)
    variables = [f"{k}={v}".encode() for k, v in os.environ.items()]
    args = [a.encode() for a in argv]
    rc = lib.posix_spawn(
        None, args[0], None, ctypes.byref(attr),
        (ctypes.c_char_p * (len(args) + 1))(*args, None),
        (ctypes.c_char_p * (len(variables) + 1))(*variables, None),
    )
    sys.exit(f"cannot start the program: {os.strerror(rc)}")


if sys.argv[1:] == ["list"]:
    print(json.dumps(processes(), separators=(",", ":")))
elif len(sys.argv) > 2 and sys.argv[1] == "exec":
    become(sys.argv[2:])
else:
    sys.exit(__doc__)
