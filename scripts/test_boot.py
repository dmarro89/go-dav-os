import argparse
import os
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor

from agent_bridge import response_for_payload
from agent_bridge_protocol import decode_agent_request, encode_agent_response
from agent_bridge_provider import FakeProvider
from agent_bridge_transport import connect


def read_log(log_file, offset=0):
    if not os.path.exists(log_file):
        return ""
    with open(log_file, "rb") as log:
        log.seek(offset)
        return log.read().decode(errors="replace")


def check_log_for(target, log_file, timeout=5, offset=0):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if target in read_log(log_file, offset):
            return True
        time.sleep(0.1)
    return False


def create_disk_image(disk_img):
    print(f"Creating empty {disk_img} (20MB)...")
    with open(disk_img, "wb") as f:
        f.write(b"\0" * (20 * 1024 * 1024))


def send_keys(process, *keys):
    """Send raw QEMU key names without pressing Enter."""
    for key in keys:
        try:
            process.stdin.write(f"sendkey {key}\n")
            process.stdin.flush()
        except BrokenPipeError:
            print("Error: QEMU closed stdin (crashed?)")
            return
        time.sleep(0.1)


def run_history_navigation_case(process, log_file):
    """Check Up/Down history navigation and draft restore through the guest."""
    run_shell_case(process, log_file, "version", "DavOS 0.6.0 (64bit)")

    # Up recalls the previous command, Enter runs it again.
    offset = os.path.getsize(log_file)
    send_keys(process, "up", "ret")
    if not check_log_for("DavOS 0.6.0 (64bit)", log_file, timeout=6, offset=offset):
        fail_with_log("Up arrow did not recall the previous command.", process, log_file)

    # A half-typed draft is restored when navigating back down.
    # Type "he", Up (shows "version"), Down (draft "he" returns), finish "lp".
    offset = os.path.getsize(log_file)
    send_keys(process, "h", "e", "up", "down", "l", "p", "ret")
    if not check_log_for("Try it now:", log_file, timeout=6, offset=offset):
        fail_with_log("Draft was not restored after Up then Down.", process, log_file)
    print("Test Passed: history navigation and draft restore.")


def start_qemu(iso_path, disk_img, log_file, serial_socket=None):
    cmd = [
        "qemu-system-x86_64",
        "-cdrom",
        iso_path,
        "-drive",
        f"file={disk_img},format=raw",
        "-debugcon",
        f"file:{log_file}",
    ]
    if serial_socket:
        if os.path.exists(serial_socket):
            os.remove(serial_socket)
        cmd.extend(
            ["-serial", f"unix:{serial_socket},server=on,wait=off"],
        )
    else:
        cmd.extend(["-serial", "none"])
    cmd.extend(
        [
            "-monitor",
            "stdio",
            "-display",
            "none",
            "-no-reboot",
            "-no-shutdown",
        ],
    )
    return subprocess.Popen(
        cmd,
        stdin=subprocess.PIPE,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.PIPE,
        text=True,
    )


def stop_qemu(process):
    if process.poll() is None:
        process.terminate()
        try:
            process.wait(timeout=2)
        except subprocess.TimeoutExpired:
            process.kill()
    if process.stdin is not None:
        process.stdin.close()
    if process.stderr is not None:
        process.stderr.close()


def fail_with_log(message, process, log_file):
    print(f"ERROR: {message}")
    if process.poll() is not None:
        print(f"QEMU process exited with code {process.returncode}")
        print("--- QEMU stderr ---")
        print(process.stderr.read())
        print("-------------------")

    print(f"--- {log_file} content ---")
    if os.path.exists(log_file):
        with open(log_file, "r", errors="ignore") as f:
            print(f.read())
    else:
        print(f"{log_file} not found.")
    print("--------------------------")
    sys.exit(1)


def wait_for_boot(process, log_file):
    print("Waiting for boot prompt...")
    if not check_log_for("Welcome to DavOS", log_file, timeout=12):
        fail_with_log("Timeout waiting for DavOS prompt.", process, log_file)
    print("Boot successful.")


# QEMU sendkey names physical US keys, so punctuation depends on the guest layout.
PUNCTUATION_KEYS = {
    "us": {".": "dot", "-": "minus", "_": "shift-minus"},
    "it": {".": "dot", "-": "slash", "_": "shift-slash"},
}


def send_shell_command(process, cmd_text, keys=None):
    print(f"Sending '{cmd_text}' command via QEMU monitor...")
    keys = {" ": "spc", **(keys or {})}
    for ch in cmd_text:
        key = keys.get(ch, ch)
        try:
            process.stdin.write(f"sendkey {key}\n")
            process.stdin.flush()
        except BrokenPipeError:
            print("Error: QEMU closed stdin (crashed?)")
            break
        time.sleep(0.1)

    try:
        process.stdin.write("sendkey ret\n")
        process.stdin.flush()
    except BrokenPipeError:
        print("Error: QEMU closed stdin while sending Enter.")
    time.sleep(0.1)


def run_agent_transport_probe(process, log_file, serial_socket):
    probe = subprocess.Popen(
        [
            sys.executable,
            "scripts/agent_transport_probe.py",
            "--socket",
            serial_socket,
        ],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    try:
        run_shell_case(process, log_file, "agent transport ping", "Agent transport: connected")
        try:
            probe.wait(timeout=2)
        except subprocess.TimeoutExpired:
            fail_with_log("Host transport probe did not exit.", process, log_file)
        if probe.returncode != 0:
            print("--- Agent transport probe stderr ---")
            print(probe.stderr.read())
            print("------------------------------------")
            fail_with_log("Host transport probe failed.", process, log_file)

        run_shell_case(process, log_file, "agent transport ping", "agent: transport timeout")
        run_shell_case(process, log_file, "version", "DavOS 0.6.0 (64bit)")
    finally:
        if probe.poll() is None:
            probe.terminate()
            probe.wait(timeout=2)
        if probe.stdout is not None:
            probe.stdout.close()
        if probe.stderr is not None:
            probe.stderr.close()


def run_shell_case(process, log_file, command, *expected_outputs, timeout=6, keys=None):
    offset = os.path.getsize(log_file)
    send_shell_command(process, command, keys)
    for expected in expected_outputs:
        if not check_log_for(expected, log_file, timeout=timeout, offset=offset):
            fail_with_log(
                f"Timeout waiting for {expected!r} from command {command!r}.",
                process,
                log_file,
            )
    print(f"Test Passed: {command!r} command executed successfully.")
    return offset


def read_fat_listing(process, log_file):
    """Run fatls and return the directory listing from Root Directory onward."""
    offset = os.path.getsize(log_file)
    run_shell_case(process, log_file, "fatls", "Root Directory:")
    deadline = time.monotonic() + 5
    while time.monotonic() < deadline:
        output = read_log(log_file, offset)
        # The shell prompt is "> " (trailing space); wait until it follows
        # the listing and return only the listing body so any earlier prompt
        # or command echo before "Root Directory:" cannot skew comparisons.
        marker = output.find("Root Directory:")
        if marker != -1:
            prompt_idx = output.find("> ", marker)
            if prompt_idx != -1:
                return output[marker:prompt_idx]
        time.sleep(0.05)
    fail_with_log("fatls output did not finish with a prompt.", process, log_file)


def reply_to_bridge_request(transport, provider, fault):
    payload = transport.receive(time.monotonic() + 8)
    if fault == "timeout":
        print(f"Agent bridge DV/1: rx={len(payload)} tx=0 event=withheld")
        return
    event = "reply"
    response = response_for_payload(payload, provider)
    if fault == "malformed":
        # Keep the serial frame and exchange ID valid while omitting the plan.
        exchange_id = decode_agent_request(payload)["exchangeId"]
        response = encode_agent_response({"exchangeId": exchange_id})
        event = "malformed_plan"
    transport.send(response, time.monotonic() + 2)
    print(f"Agent bridge DV/1: rx={len(payload)} tx={len(response)} event={event}")


def read_llm_context(process, log_file):
    last_field = "  planner mode: llm"
    offset = run_shell_case(process, log_file, "agent context", "Agent context:", last_field)
    output = read_log(log_file, offset)
    return output.partition("Agent context:")[2].partition(last_field)[0]


def assert_bridge_failure(process, log_file, command, offset, context):
    output = read_log(log_file, offset)
    if "agent: files listed" in output or "agent: no files" in output:
        fail_with_log(f"{command!r} executed an action after failure.", process, log_file)
    if read_llm_context(process, log_file) != context:
        fail_with_log(f"{command!r} changed Agent context after failure.", process, log_file)


def run_agent_bridge_suite(process, log_file, serial_socket):
    with connect(serial_socket, time.monotonic() + 2) as transport, ThreadPoolExecutor(max_workers=1) as pool:
        provider = FakeProvider()

        def bridge_case(command, *expected_outputs, fault=None, timeout=6):
            host = pool.submit(reply_to_bridge_request, transport, provider, fault)
            offset = run_shell_case(process, log_file, command, *expected_outputs, timeout=timeout)
            host.result(timeout=2)
            return offset

        bridge_case("agent llm status", "LLM bridge: available", "Provider: fake")
        bridge_case("agent mode llm", "Planner switched to: llm")
        run_shell_case(process, log_file, "write notes keep", "warning: file saved in memory and will be lost on reboot.> ")
        bridge_case("agent ask show me the files", "notes  size=4", "agent: files listed")
        bridge_case("agent ask tell me a joke", "agent: no allowed action matched")
        bridge_case("agent ask delete notes", 'Agent understood: delete file "notes"', "Confirm? type: yes (or 'no' to cancel)")
        run_shell_case(process, log_file, "no", "agent: action cancelled")
        run_shell_case(process, log_file, "cat notes", "keep> ")
        bridge_case("agent ask delete notes", 'Agent understood: delete file "notes"', "Confirm? type: yes (or 'no' to cancel)")
        run_shell_case(process, log_file, "yes", "ok> ")
        bridge_case("agent ask show me the files", "agent: no files")

        context = read_llm_context(process, log_file)
        for expected in ("last input: show me the files", "last intent: list_files", "last action: list_files"):
            if expected not in context:
                fail_with_log(f"Agent context did not contain {expected!r}.", process, log_file)

        for fault, error in (
            ("malformed", "agent: malformed bridge response"),
            ("timeout", "agent: bridge timeout"),
        ):
            command = "agent ask list files"
            offset = bridge_case(command, f"{error}> ", fault=fault, timeout=20)
            assert_bridge_failure(process, log_file, command, offset, context)

        bridge_case("agent ask show me the version", "agent: version shown")

    command = "agent ask list files"
    error = "agent: bridge timeout"
    context = read_llm_context(process, log_file)
    offset = run_shell_case(process, log_file, command, f"{error}> ", timeout=20)
    assert_bridge_failure(process, log_file, command, offset, context)
    run_shell_case(process, log_file, "agent mode deterministic", "Planner switched to: deterministic")


def run_functional_suite(iso_path, disk_img, log_file):
    if os.path.exists(log_file):
        os.remove(log_file)

    serial_socket = "qemu-agent.sock"
    process = start_qemu(iso_path, disk_img, log_file, serial_socket)
    try:
        wait_for_boot(process, log_file)
        run_agent_transport_probe(process, log_file, serial_socket)

        test_cases = [
            ("help", ["Work with temporary files", "Save files across reboots", "run hello", "agent help"]),
            ("version", ["DavOS 0.6.0 (64bit)"]),
            ("ls", ["(empty) Try: write notes hello"]),
            ("write notes hello", ["warning: file saved in memory and will be lost on reboot.> "]),
            ("ls", ["notes  size=5"]),
            ("agent show files", ["notes  size=5", "agent: files listed"]),
            (
                "agent context",
                [
                    "Agent context:",
                    "last input: agent show files",
                    "last intent: list_files",
                    "last action: list_files",
                    "request count: 1",
                    "planner mode: deterministic",
                ],
            ),
            ("agent help", ["Agent commands:", "agent delete <name>", "agent llm status"]),
            ("agent show history", ["agent: history listed"]),
            ("agent show version", ["DavOS 0.6.0 (64bit)", "agent: version shown"]),
            ("agent show ticks", ["agent: ticks shown"]),
            ("agent show memorymap", ["base=0x", "agent: memory map shown"]),
            ("agent read notes", ["hello", "agent: file read"]),
            ("agent stat notes", ["page=0x", "size=5", "agent: file stat"]),
            ("agent delete notes", ["Agent understood: delete file \"notes\"", "This action may remove data.", "Confirm? type: yes (or 'no' to cancel)"]),
            ("yes", ["ok> "]),
            ("agent show files", ["agent: no files"]),
            ("agent mode", ["Current planner: deterministic"]),
            ("agent mode deterministic", ["Planner switched to: deterministic"]),
            ("agent llm status", ["LLM bridge: unavailable"]),
            ("agent mode llm", ["agent: llm bridge unavailable (try: agent show files)"]),
            ("agent mode", ["Current planner: deterministic"]),
            ("agent show files", ["agent: no files"]),
            ("fatinit", ["FAT16: Invalid Signature. Run 'fatformat' first (only if you intend to initialize this disk).", "FAT16 Init Failed"]),
            ("fatformat", ["Warning: fatformat removes all existing files on the disk.", "Confirm? type: yes"]),
            ("no", ["fatformat: cancelled"]),
            ("fatformat", ["Confirm? type: yes"]),
            ("yes", ["FAT16 Formatted"]),
            ("fatinit", ["FAT16 Initialized"]),
            ("fatcreate test hi", ["File created"]),
            ("fatls", ["TEST"]),
            ("fatread test", ["hi"]),
            ("fatformat", ["Confirm? type: yes"]),
            ("no", ["fatformat: cancelled"]),
            ("fatread test", ["hi"]),
            ("fatformat", ["Confirm? type: yes"]),
            ("yes", ["FAT16 Formatted"]),
            ("fatinit", ["FAT16 Initialized"]),
            ("fatread test", ["File not found"]),
            ("fatcreate abcdefgh eight", ["File created"]),
            ("fatread abcdefgh", ["eight"]),
            ("layout", ["current layout:"]),
            ("layout us", ["layout: switched to us"]),
            ("layout it", ["layout: switched to it"]),
            ("run", ["Usage: run <program> (Try: run hello)"]),
            ("run hello", ["hello from userland", "Process exited with status 0"]),
        ]

        for cmd_text, expected_outputs in test_cases:
            run_shell_case(process, log_file, cmd_text, *expected_outputs)

        # Issue #234: a rejected over-long name must leave the FAT directory
        # unchanged, so compare the real listing before and after the command.
        before_listing = read_fat_listing(process, log_file)
        run_shell_case(
            process,
            log_file,
            "fatcreate persistent hello",
            "fatcreate: name too long (max 8 characters)> ",
        )
        after_listing = read_fat_listing(process, log_file)
        if before_listing != after_listing:
            fail_with_log(
                "Rejected fatcreate changed the FAT directory.",
                process,
                log_file,
            )

        run_history_navigation_case(process, log_file)

        for name, keys in PUNCTUATION_KEYS.items():
            run_shell_case(process, log_file, f"layout {name}", f"layout: switched to {name}")
            run_shell_case(process, log_file, "echo a.b-c_d", "a.b-c_d> ", keys=keys)
            run_shell_case(
                process,
                log_file,
                "write notes.txt hello",
                "warning: file saved in memory and will be lost on reboot.> ",
                keys=keys,
            )
            run_shell_case(process, log_file, "cat notes.txt", "hello> ", keys=keys)
            run_shell_case(process, log_file, "rm notes.txt", "ok> ", keys=keys)

        run_agent_bridge_suite(process, log_file, serial_socket)
    finally:
        stop_qemu(process)
        if os.path.exists(serial_socket):
            os.remove(serial_socket)


def run_fault_probe(iso_path, disk_img, cmd_text, log_file, fault_marker="PF"):
    last_process = None
    for attempt in range(1, 4):
        if os.path.exists(log_file):
            os.remove(log_file)

        process = start_qemu(iso_path, disk_img, log_file)
        last_process = process
        try:
            print(f"Waiting for boot prompt for '{cmd_text}' (attempt {attempt}/3)...")
            if not check_log_for("Welcome to DavOS", log_file, timeout=12):
                print("Boot prompt not seen, retrying...")
                continue

            print("Boot successful.")
            send_shell_command(process, cmd_text)

            print(f"Waiting for ring3 protection fault marker ('{fault_marker}')...")
            if not check_log_for(fault_marker, log_file, timeout=6):
                fail_with_log(
                    f"Did not observe {fault_marker} marker after '{cmd_text}'.",
                    process,
                    log_file,
                )
            print(f"Test Passed: '{cmd_text}' triggered {fault_marker} as expected.")
            return
        finally:
            stop_qemu(process)
            time.sleep(1)

    fail_with_log(
        f"Timeout waiting for boot prompt while running '{cmd_text}' after retries.",
        last_process,
        log_file,
    )


def parse_args():
    parser = argparse.ArgumentParser(
        description="Run QEMU boot verification for DavOS.",
    )
    suite = parser.add_mutually_exclusive_group()
    suite.add_argument(
        "--functional",
        action="store_true",
        help="Run only the functional shell suite (skip fault probes).",
    )
    suite.add_argument(
        "--fault-probes",
        action="store_true",
        help="Run only the kread / kwrite / kpriv fault probes (skip the functional suite).",
    )
    return parser.parse_args()


def main():
    args = parse_args()
    run_functional = not args.fault_probes
    run_faults = not args.functional

    iso_path = "build/dav-go-os.iso"

    if not os.path.exists(iso_path):
        print(f"ERROR: ISO not found at {iso_path}. Build it first.")
        sys.exit(1)

    print(f"Starting QEMU verification for {iso_path}...")

    if run_functional:
        disk_img = "disk.img"
        create_disk_image(disk_img)
        run_functional_suite(iso_path, disk_img, "qemu.log")

    if run_faults:
        # Each probe must run in its own VM instance because a #PF is terminal here.
        kread_disk = "disk_kread.img"
        kwrite_disk = "disk_kwrite.img"
        kpriv_disk = "disk_kpriv.img"
        create_disk_image(kread_disk)
        create_disk_image(kwrite_disk)
        create_disk_image(kpriv_disk)
        run_fault_probe(iso_path, kread_disk, "run kread", "qemu_kread.log", "PF")
        run_fault_probe(iso_path, kwrite_disk, "run kwrite", "qemu_kwrite.log", "PF")
        run_fault_probe(iso_path, kpriv_disk, "run kpriv", "qemu_kpriv.log", "GP")

    print("All QEMU checks passed.")


if __name__ == "__main__":
    main()
