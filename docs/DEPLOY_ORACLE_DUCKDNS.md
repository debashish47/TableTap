# Deploying TableTap on Oracle Cloud Always Free + DuckDNS + Caddy

This guide deploys the full TableTap stack (React SPA + Go API/WebSockets + private PostgreSQL 16 + automatic HTTPS via Caddy) on **one free Linux VPS** with **console OTPs** (`OTP_PROVIDER=local`).

> **Security note:** Only ports `80` and `443` (plus SSH `22`) are exposed. PostgreSQL (`5432`) and backend (`8080`) stay on a private Docker network and are never reachable from the internet.

---

## 1. Create an Oracle Cloud Always Free VM
1. Sign up for Oracle Cloud Free Tier (identity card verification required; choose a home region close to your users).
2. Create a **Compute Instance**:
   - **OS:** Ubuntu 22.04 or 24.04 LTS
   - **Shape:** `VM.Standard.A1.Flex` (Ampere ARM — Always Free eligible; e.g., 1–2 OCPU, 6–12 GB RAM) or `VM.Standard.E2.1.Micro` (AMD — 1 GB RAM; add swap if using AMD)
   - Upload your SSH public key and note the instance's **public IPv4 address**.
3. **Open HTTP/HTTPS in Oracle VCN Security List:**
   - Networking → Virtual Cloud Networks → your subnet → Security List → **Add Ingress Rules**:
     - Source `0.0.0.0/0`, TCP port `80`
     - Source `0.0.0.0/0`, TCP port `443`
     - Source `0.0.0.0/0`, UDP port `443` (optional, HTTP/3)
   - Do **not** open `5432` or `8080`.

## 2. Point a Free DuckDNS Subdomain at the VM
1. Sign in at [duckdns.org](https://www.duckdns.org/).
2. Create a subdomain (e.g., `my-tabletap` → `my-tabletap.duckdns.org`).
3. Paste your Oracle VM's public IPv4 address and click **update ip**.
4. Confirm DNS resolves from your laptop:
   ```bash
   dig +short my-tabletap.duckdns.org
   ```

## 3. Prepare the VPS (SSH into your VM)
1. **Allow ports 80/443 in the VM firewall** (Oracle Ubuntu images ship with restrictive `iptables` rules by default):
   ```bash
   sudo iptables -I INPUT 6 -m state --state NEW -p tcp --dport 80 -j ACCEPT
   sudo iptables -I INPUT 6 -m state --state NEW -p tcp --dport 443 -j ACCEPT
   sudo iptables -I INPUT 6 -m state --state NEW -p udp --dport 443 -j ACCEPT
   sudo netfilter-persistent save
   ```
2. **Install Docker & Compose plugin:**
   ```bash
   curl -fsSL https://get.docker.com | sudo sh
   sudo usermod -aG docker "$USER"
   newgrp docker
   docker compose version
   ```
   *(If using the 1 GB AMD micro VM, add a 2 GB swap file so builds don't OOM.)*

## 4. Clone TableTap & Configure `.env.prod`
```bash
git clone https://github.com/debashish47/TableTap.git
cd TableTap
cp .env.prod.example .env.prod
chmod 600 .env.prod
```
Generate strong random secrets:
```bash
openssl rand -hex 24      # use for POSTGRES_PASSWORD
openssl rand -base64 48   # use for OTP_HMAC_SECRET
```
Edit `.env.prod` (`nano .env.prod`) and set:
- `DOMAIN=my-tabletap.duckdns.org` *(no `https://`)*
- `POSTGRES_PASSWORD=<generated>`
- `OTP_HMAC_SECRET=<generated>`
- Keep `APP_ENV=development` and `OTP_PROVIDER=local` for console-OTP demo mode.

## 5. Build, Migrate, and Start
```bash
# Build images and start PostgreSQL first
docker compose -f docker-compose.prod.yml --env-file .env.prod up -d --build postgres

# Run SQL migrations explicitly
docker compose -f docker-compose.prod.yml --env-file .env.prod run --rm backend -migrate-only

# Start backend, frontend, and Caddy (Caddy fetches Let's Encrypt TLS automatically)
docker compose -f docker-compose.prod.yml --env-file .env.prod up -d --build
```
Check health:
```bash
curl -fsS https://my-tabletap.duckdns.org/health/ready
```

## 6. Bootstrap Your First Restaurant & Admin (One-Time)
```bash
docker compose -f docker-compose.prod.yml --env-file .env.prod run --rm \
  -e BOOTSTRAP_RESTAURANT_NAME='Spice Garden' \
  -e BOOTSTRAP_RESTAURANT_SLUG='spice-garden' \
  -e BOOTSTRAP_ADMIN_NAME='Owner' \
  -e BOOTSTRAP_ADMIN_PHONE='+919876543210' \
  -e BOOTSTRAP_ADMIN_PASSWORD='ReplaceWithStrongPassword1!' \
  --entrypoint /app/tabletap-bootstrap backend
```

## 7. Using & Operating the Deployed App
- **Open:** `https://my-tabletap.duckdns.org`
- **Staff login:** `https://my-tabletap.duckdns.org/staff/login`
- **Read guest console OTPs:**
  ```bash
  docker compose -f docker-compose.prod.yml --env-file .env.prod logs -f backend
  ```
- **Print QR codes from your live `https://` domain** — phones can now scan them directly, and kitchen/waiter/guest pages will show **`Live`** (WebSockets via Caddy).

## 8. Updating After a `git push`
```bash
cd ~/TableTap
git pull
docker compose -f docker-compose.prod.yml --env-file .env.prod run --rm backend -migrate-only
docker compose -f docker-compose.prod.yml --env-file .env.prod up -d --build backend frontend
```

## 9. Daily Automated Database Backup (Recommended)
Add a daily cron job (`crontab -e`) saving compressed dumps (and sync off-VM to S3/R2 for pilot use):
```cron
0 3 * * * cd /home/ubuntu/TableTap && docker compose -f docker-compose.prod.yml --env-file .env.prod exec -T postgres pg_dump -U tabletap -Fc tabletap > /home/ubuntu/backups/tabletap-$(date +\%F).dump
```
*(Run `mkdir -p /home/ubuntu/backups && chmod 700 /home/ubuntu/backups` first.)*

## 10. Upgrading Later to Real `APP_ENV=production`
Before serving real paying guests:
1. Add a real SMS OTP provider adapter (e.g., MSG91) under `backend/internal/notification/` and set `OTP_PROVIDER=<provider>`.
2. Enable PostgreSQL TLS (`sslmode=require`/`verify-full`) or move to a managed PostgreSQL 16 instance.
3. Switch `APP_ENV=production` in `.env.prod` (which enables `Secure` cookies, HSTS, and fail-closed production checks) and redeploy.
