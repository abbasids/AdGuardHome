#!/usr/bin/env python3
"""Import local DNS A/AAAA records from Pi-hole into AdGuard Home.

Supports:
  - Pi-hole v5 `/etc/pihole/custom.list` (hosts-file format: `<IP> <domain>`)
  - Pi-hole v6 `/etc/pihole/pihole.toml` (`hosts = [ "<IP> <domain>", ... ]`)

Because this custom AdGuard Home build automatically synthesizes PTR reverse
lookup records and runtime client hostnames from enabled A/AAAA rewrites,
importing your Pi-hole local DNS records replaces both forward and reverse
lookups in a single step.

Usage:
  python3 import-pihole-dns.py \
      --source /path/to/custom.list \
      --url http://192.168.1.10:8088 \
      --user admin --password 'your-password' \
      --dry-run
"""

import argparse
import base64
import ipaddress
import json
import re
import sys
import urllib.error
import urllib.request
from pathlib import Path


def parse_hosts_lines(lines):
    """Parse `<ip> <hostname> [aliases...]` lines into (domain, ip) pairs."""
    records = []
    for raw in lines:
        line = raw.split("#", 1)[0].strip()
        if not line:
            continue
        parts = line.split()
        if len(parts) < 2:
            continue
        ip_str = parts[0]
        try:
            ip = ipaddress.ip_address(ip_str)
        except ValueError:
            continue
        if ip.is_unspecified or ip.is_loopback:
            continue
        for domain in parts[1:]:
            domain = domain.strip().rstrip(".").lower()
            if domain:
                records.append((domain, str(ip)))
    return records


def load_pihole_records(path: Path):
    """Load local DNS A/AAAA records from Pi-hole v5 custom.list or v6 pihole.toml."""
    text = path.read_text(encoding="utf-8")
    if path.suffix.lower() == ".toml":
        # Extract strings inside `hosts = [ ... ]` under [dns] in pihole.toml.
        match = re.search(r"^\s*hosts\s*=\s*\[(.*?)\]", text, re.MULTILINE | re.DOTALL)
        if not match:
            return []
        entries = re.findall(r'"([^"]+)"|\'([^\']+)\'', match.group(1))
        lines = [a or b for a, b in entries]
        return parse_hosts_lines(lines)
    return parse_hosts_lines(text.splitlines())


def api_request(url, method="GET", body=None, auth_header=None):
    data = None
    headers = {"Accept": "application/json"}
    if auth_header:
        headers["Authorization"] = auth_header
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"

    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    with urllib.request.urlopen(req, timeout=10) as resp:
        raw = resp.read().decode("utf-8").strip()
        return json.loads(raw) if raw else None


def main():
    parser = argparse.ArgumentParser(
        description="Import Pi-hole local DNS records into AdGuard Home (auto-PTR enabled)."
    )
    parser.add_argument(
        "--source",
        required=True,
        type=Path,
        help="Path to Pi-hole custom.list (v5) or pihole.toml (v6)",
    )
    parser.add_argument(
        "--url",
        required=True,
        help="AdGuard Home base URL (e.g. http://192.168.1.10:8088)",
    )
    parser.add_argument("--user", default="", help="AdGuard Home admin username")
    parser.add_argument("--password", default="", help="AdGuard Home admin password")
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="Preview records to import without modifying AdGuard Home",
    )
    args = parser.parse_args()

    if not args.source.is_file():
        print(f"Error: source file not found: {args.source}", file=sys.stderr)
        return 1

    records = load_pihole_records(args.source)
    if not records:
        print("No A/AAAA records found in source file.")
        return 0

    # Deduplicate preserving order.
    seen = set()
    unique_records = []
    for rec in records:
        if rec not in seen:
            seen.add(rec)
            unique_records.append(rec)

    base = args.url.rstrip("/")
    auth_header = None
    if args.user:
        token = base64.b64encode(f"{args.user}:{args.password}".encode("utf-8")).decode("ascii")
        auth_header = f"Basic {token}"

    existing = set()
    if not args.dry_run:
        try:
            current = api_request(f"{base}/control/rewrite/list", auth_header=auth_header) or []
            for item in current:
                existing.add((item.get("domain", "").lower(), item.get("answer", "")))
        except urllib.error.URLError as exc:
            print(f"Error contacting AdGuard Home at {base}: {exc}", file=sys.stderr)
            return 1

    added = 0
    skipped = 0
    for domain, ip in unique_records:
        if (domain, ip) in existing:
            print(f"[skip]  {domain} -> {ip} (already exists)")
            skipped += 1
            continue
        if args.dry_run:
            print(f"[dry]   {domain} -> {ip} (will auto-generate PTR)")
            added += 1
            continue
        try:
            api_request(
                f"{base}/control/rewrite/add",
                method="POST",
                body={"domain": domain, "answer": ip, "enabled": True},
                auth_header=auth_header,
            )
            print(f"[added] {domain} -> {ip} (+ auto-PTR)")
            added += 1
        except urllib.error.HTTPError as exc:
            err_body = exc.read().decode("utf-8", errors="replace").strip()
            print(f"[error] {domain} -> {ip}: HTTP {exc.code} {err_body}", file=sys.stderr)

    print(f"\nDone: {added} imported, {skipped} skipped.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
