"""Linux helper. Bind outside, then connect inside a private network namespace."""

import json
import os
import platform
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path


def send(value):
    print(json.dumps(value), flush=True)


def pump(src, dst):
    try:
        while chunk := src.recv(65536):
            dst.sendall(chunk)
    except OSError:
        pass
    finally:
        try:
            dst.shutdown(socket.SHUT_WR)
        except OSError:
            pass


def bridge(client, port):
    with client:
        try:
            with socket.create_connection(("127.0.0.1", port), timeout=90) as upstream:
                for sock in (client, upstream):
                    sock.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
                back = threading.Thread(target=pump, args=(upstream, client))
                back.start()
                pump(client, upstream)
                back.join()
        except OSError:
            pass


def serve(listener, port):
    while True:
        client, _ = listener.accept()
        threading.Thread(target=bridge, args=(client, port), daemon=True).start()


def configure(rtt, rate, loss):
    os.unshare(os.CLONE_NEWNET)
    subprocess.run(["ip", "link", "set", "lo", "mtu", "1500", "up"], check=True)
    subprocess.run(
        ["ethtool", "-K", "lo", "tso", "off", "gso", "off", "gro", "off"],
        check=True,
        stdout=sys.stderr,
    )
    if rtt:
        subprocess.run(
            [
                "tc",
                "qdisc",
                "add",
                "dev",
                "lo",
                "root",
                "netem",
                "delay",
                f"{rtt / 2}ms",
                "rate",
                f"{rate}mbit",
                "loss",
                f"{loss}%",
                "seed",
                "827",
            ],
            check=True,
        )


def stats(pid):
    proc = Path(f"/proc/{pid}")
    fields = (proc / "stat").read_text().split()
    return {
        "cpuMs": sum(map(int, fields[13:15])) * 1000 / os.sysconf("SC_CLK_TCK"),
        "rss": int((proc / "statm").read_text().split()[1]) * os.sysconf("SC_PAGE_SIZE"),
        "time": time.monotonic(),
    }


def run():
    source, uid, rtt, rate, loss = sys.argv[1:]
    listener = socket.create_server(("127.0.0.1", 0))
    configure(int(rtt), int(rate), float(loss))
    if int(uid) == 0:
        raise ValueError("Run the fixture as a non-root user")
    os.setgroups([])
    os.setgid(int(uid))
    os.setuid(int(uid))
    with tempfile.TemporaryDirectory(dir="/tmp") as directory:
        for name in ("server", "extract", "Benchmark Ch01.cbz", "Benchmark Ch02.cbz"):
            shutil.copyfile(Path(source) / name, Path(directory) / name)
        for name in ("server", "extract"):
            (Path(directory) / name).chmod(0o700)
        if not int(rtt):
            send(
                subprocess.check_output(
                    [
                        "./extract",
                        "-test.bench=BenchmarkExtract",
                        "-test.benchmem",
                        "-test.count=5",
                        "-test.benchtime=500ms",
                    ],
                    cwd=directory,
                    text=True,
                )
            )
        with subprocess.Popen(
            ["./server"], cwd=directory, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True
        ) as server:
            try:
                port, session = json.loads(server.stdout.readline())
                threading.Thread(target=serve, args=(listener, port), daemon=True).start()
                send(
                    [
                        listener.getsockname()[1],
                        session,
                        platform.release(),
                        subprocess.check_output(["tc", "qdisc", "show", "dev", "lo"], text=True),
                    ]
                )
                for command in sys.stdin:
                    if command.strip() == "stats":
                        send(stats(server.pid))
                    elif command.strip() == "tc":
                        send(
                            subprocess.check_output(
                                ["tc", "-s", "qdisc", "show", "dev", "lo"], text=True
                            )
                        )
                    else:
                        server.stdin.write(command)
                        server.stdin.flush()
                        for line in server.stdout:
                            if line.strip() == "true":
                                send(True)
                                break
            finally:
                server.stdin.close()
                server.wait(timeout=10)


if __name__ == "__main__":
    run()
