# osHealth Roadmap

OS health plugin. Feature parity with monokit1 `osHealth/` (plus versionCheck via vlib).

## Features

- [X] Disk usage check vs limit (filesystem allow-list, excluded mountpoints), alarm + Redmine issue
  - [X] Markdown table of exceeded partitions in alarm body
  - [X] Per-mountpoint percent-increase Redmine notes (only note when usage grew since last report)
  - [X] Recovery closes the issue and clears percent tracking
- [X] RAM usage check vs limit, alarm
  - [X] Top-N processes by memory in alarm
  - [X] Redmine issue on RAM alarm
- [X] System load check vs core-count multiplier, alarm + Redmine issue
  - [X] Top-N processes by CPU in alarm
  - [ ] Separate issue-multiplier threshold with its own interval
- [X] ZFS pool health check (alarm + Redmine issue on non-ONLINE pools)
  - [ ] `zpool clear` auto-clear of degraded pools (zfs.auto-clear)
  - [ ] Per-dataset usage checks vs limit
- [X] systemd unit monitoring (service-health-alarm services list), alarm + Redmine issue
  - [X] SysV init fallback for Linux without systemd, rc.d support on FreeBSD
- [X] Power/battery check (power-alarm)
- [X] Version tracking for installed services via vlib (asterisk, caddy, docker, frankenphp, haproxy, jenkins, mariadb, mongodb, mysql, nginx, opnsense, postal, postgres, prometheus, proxmox, rabbitmq, redis, valkey, vault, zabbix, zimbra)
  - [X] Redmine news on version change (monokit1 versionCheck.CreateNews)
  - [X] End-of-life checks via endoflife.date with 24h throttle and notified-version dedupe
- [ ] journald log shipping to the server API (incremental watermark, priority→level mapping) — depends on base client/server API
- [X] Windows refusal message pointing at winHealth
