# Deploying Custom AdGuard Home (Auto-PTR) on Synology NAS

This custom build of **AdGuard Home v1.0.3** adds automatic reverse DNS (`PTR`) synthesis and instant runtime client hostname resolution for all enabled `A` and `AAAA` DNS rewrites — letting you retire Pi-hole completely while keeping your router as DHCP server.

## What This Build Adds

1. **Automatic PTR Records from A & AAAA Rewrites**
   - Adding an A record (e.g., `nas.home.lan` → `192.168.1.50`) or AAAA record (`nas.home.lan` → `fd00::50`) in **Filters → DNS rewrites** automatically answers reverse DNS queries (`50.1.168.192.in-addr.arpa` / `*.ip6.arpa`).
   - Wildcards (`*.apps.home.lan`), CNAMEs, disabled rules, and null-IP blocks (`0.0.0.0` / `::`) are safely excluded from PTR generation.
   - Controlled via **Filters → DNS rewrites → Auto-generate reverse DNS (PTR) records** (YAML: `filtering.rewrites_auto_ptr`, default `true`).

2. **Instant Client Hostnames in Dashboard & Query Log**
   - Client IPs matching an enabled A/AAAA rewrite immediately display their hostname (`Source: DNS rewrites`) across the Dashboard, Query Log, and Clients list — without needing Pi-hole or waiting for an external rDNS cache TTL.
   - Internal reverse lookups (`Server.Exchange`) resolve A/AAAA rewrites first, then fall back to your router for dynamic DHCP clients.

---

## Step 1: Prepare Folders on Your Synology NAS

SSH into your Synology NAS and create persistent folders for the new instance (separate from your existing AdGuard Home):

```bash
mkdir -p /volume1/docker/adguardhome-autoptr/work \
         /volume1/docker/adguardhome-autoptr/conf
```

Copy this repository (or clone your fork) to `/volume1/docker/adguardhome-autoptr-src`, or transfer the pre-built image tar if built on another machine:

```bash
# If loading a pre-built image archive on Synology:
sudo docker load -i adguardhome-autoptr-v1.0.3.tar
```

---

## Step 2: Run Side-by-Side (Safe Testing — Zero Downtime)

Choose **one** of the two side-by-side Compose files:

### Option A — Alternate Ports (Fastest, Works on Every Synology)

Uses `docker-compose.side-by-side.yml` (DNS on port `5353`, setup wizard on `3080`, admin UI on `8088`):

```bash
sudo docker compose -f deploy/synology/docker-compose.side-by-side.yml up -d --build
```

1. Open `http://<SYNOLOGY_IP>:3080` in your browser to finish the initial setup wizard:
   - **Admin Web Interface**: Port `80` (mapped to host `8088`)
   - **DNS Server**: Port `53` (mapped to host `5353`)
2. Afterwards, manage the new instance at `http://<SYNOLOGY_IP>:8088`.

### Option B — Dedicated LAN IP via Macvlan (Real Port-53 Testing on a Test Device)

Edit `deploy/synology/docker-compose.macvlan.yml` (`parent` interface, `subnet`, `gateway`, and an unused `ipv4_address` outside your router's DHCP range), then start:

```bash
sudo docker compose -f deploy/synology/docker-compose.macvlan.yml up -d --build
```

Complete setup at `http://<MACVLAN_IP>:3000`, then manually set DNS on **one** test laptop/phone to `<MACVLAN_IP>` to test real browsing + A/PTR resolution.

---

## Step 3: Configure Router Fallback for Dynamic DHCP Clients

Because your router handles DHCP:

1. In the new AdGuard Home UI, open **Settings → DNS settings**.
2. Scroll to **Private reverse DNS servers** and enter your router's LAN IP (e.g., `192.168.1.1`).
3. Enable both:
   - **Use private reverse DNS resolvers**
   - **Enable reverse resolving of clients' IP addresses**
4. Click **Apply**.

Resolution order is now:
1. **Your A/AAAA DNS rewrites** (instant local A + auto-PTR + client hostname)
2. **Router Private reverse DNS** (fallback for dynamic DHCP devices without static A records)

---

## Step 4: Migrate Local DNS Records from Pi-hole

Export your Pi-hole local DNS file (`/etc/pihole/custom.list` for Pi-hole v5, or `/etc/pihole/pihole.toml` for Pi-hole v6) and run the included importer:

```bash
# Dry run first:
python3 deploy/synology/import-pihole-dns.py \
  --source /path/to/custom.list \
  --url http://<SYNOLOGY_IP>:8088 \
  --user <ADMIN_USER> --password '<ADMIN_PASS>' \
  --dry-run

# Import for real:
python3 deploy/synology/import-pihole-dns.py \
  --source /path/to/custom.list \
  --url http://<SYNOLOGY_IP>:8088 \
  --user <ADMIN_USER> --password '<ADMIN_PASS>'
```

Or add records manually under **Filters → DNS rewrites → Add DNS rewrite** (e.g., `nas.home.lan` → `192.168.1.50`).

---

## Step 5: Verify Forward A + Automatic Reverse PTR Lookups

From any computer on your LAN (for Option A on port `5353`; omit `-p 5353` for Option B):

```bash
# Forward A lookup
dig @<SYNOLOGY_IP> -p 5353 nas.home.lan A +short
# Expected: 192.168.1.50

# Automatic reverse PTR lookup (without Pi-hole!)
dig @<SYNOLOGY_IP> -p 5353 -x 192.168.1.50 +short
# Expected: nas.home.lan.

# Dynamic router DHCP client reverse lookup (fallback to router)
dig @<SYNOLOGY_IP> -p 5353 -x <DYNAMIC_DEVICE_IP> +short
```

Also verify in the AdGuard Home UI (**Settings → Client settings** / **Query Log**) that `192.168.1.50` shows `nas.home.lan` automatically.

---

## Step 6: Cut Over and Retire Pi-hole + Old AdGuard Home

Once everything passes testing:

1. Copy your blocklists / allowlists / custom filtering rules from your old AdGuard Home if not already configured.
2. Stop the old AdGuard Home container and stop Pi-hole.
3. If switching from Option A (`bridge` ports) to host networking:
   - Edit `/volume1/docker/adguardhome-autoptr/conf/AdGuardHome.yaml` and make sure `http.address` uses a port that does not conflict with Synology DSM (for example `0.0.0.0:8088` or `0.0.0.0:3000`) and `dns.port` is `53`.
   - Start the production Compose stack:
     ```bash
     sudo docker compose -f deploy/synology/docker-compose.side-by-side.yml down
     sudo docker compose -f deploy/synology/docker-compose.production.yml up -d
     ```
4. If staying on Option B (`macvlan`), simply update your router's DHCP DNS Server setting to point to the macvlan IP (`192.168.1.53`).
5. Decommission Pi-hole!
