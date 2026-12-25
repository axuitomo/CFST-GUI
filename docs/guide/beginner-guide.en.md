# CFST-GUI Beginner Guide

[简体中文](./beginner-guide.md) | **English**

This guide combines the 4-step quick start with the full walkthrough, covering Error 1034, reference parameters, and troubleshooting. For product positioning and minimum requirements see [README](../../README.en.md); for builds and Docker deployment see [Deployment & Build](./deployment.md).

## First-Time Install Notes

- **Windows**: Run `cfst-gui-windows-amd64.exe` (you can click "View License" at the bottom before installing to read GPL-3.0 and third-party notices; if WebView2 Runtime is reported missing, install it and re-run). Use `cfst-gui-windows-amd64-portable.exe` if you do not have admin rights.
- **Android**: Install the `arm64-v8a` APK; requires Android System WebView 111+.
- **iOS**: Ad-hoc signed IPA requiring re-signing (TrollStore / AltStore / SideStore; see [Deployment & Build](./deployment.md#ios-构建ad-hoc-签名-ipa) for the official source).
- **Linux / NAS**: See [Deployment & Build](./deployment.md#docker-compose-部署).

## Quick Start (4 Steps)

1. **Set the export directory**: Settings → Export Settings → Select Directory (default file name `result.csv`; regular directory on desktop/WebUI, SAF-authorized directory on Android).
2. **Process the COLO dictionary**: Required only for region prefiltering, country/COLO filtering, or MICS sampling. Settings → General → COLO Dictionary → click Update Dictionary, then Process Dictionary.
3. **Configure input sources**: Sources → add a URL, local file, or manual list via "+" or the bottom of the list → Check & Preview → auto-saved.
4. **Run the probe**: Dashboard → Start Task → view and export CSV in Current Results.

## Probe Stages

A complete probe task runs four stages in order:

| Stage | Main processing |
| --- | --- |
| IP Pool | Skips comments, expands CIDR ranges, resolves domains, deduplicates, and applies MICS sampling as configured |
| TCP Latency | Filters out high-latency or high-loss nodes and keeps candidates in ascending RTT order |
| Trace Probe | Requests `/cdn-cgi/trace` and validates HTTP status `200`, the returned COLO region code, and Error 1034 |
| File Speed Test | Runs download tests on nodes passing trace and records download speed (default Full Mode `full` only) |

## 1. Set the Export Directory

1. Open the Settings page.
2. Expand Export Settings.
3. Under Export Directory, click Select Directory and choose where to save exported CSV and speed test output files (runtime debug logs live under `<data-dir>/logs/` by default; only manual "Export Debug Log" writes here).
4. Adjust File Name as needed; the default is `result.csv`.
5. Save the configuration.

Desktop and WebUI use a regular file directory; Android uses a system SAF-authorized directory. Clearing the export directory falls back to the default export location.

## 2. Process the COLO Dictionary

1. Open the Settings page.
2. Expand COLO Dictionary under General.
3. Click Update Dictionary to fetch Cloudflare GEOFEED and auxiliary mapping sources; locations merges the primary source with backup naming sources (city names such as Ashburn and Dallas) into one file.
4. After the update finishes, click Process Dictionary to generate three local COLO files: Combined, IPv4, and IPv6.
5. Confirm that the GEOFEED, Combined, IPv4, and IPv6 row counts and update time have refreshed.

Clicking Update Dictionary alone does not take effect; you must also click Process Dictionary.

| Item | Meaning |
| --- | --- |
| GEOFEED | Row count of the raw IP range table |
| Combined | Merged COLO mapping (IPv4 and IPv6) |
| IPv4 / IPv6 | Row counts split by address family |
| Unmatched | GEOFEED rows that currently have no derived COLO; does not indicate a probe failure |
| Updated | Time of the last processing |

Desktop, WebUI, and Android check the COLO dictionary once on every startup: if any of the three local COLO files is missing or unreadable, it is rebuilt automatically (locally if GEOFEED already exists, otherwise fetched online). Failures are only logged and surfaced in the next probe result notice without blocking probing.

Existing installations upgrading from older dictionaries should run Update Dictionary and Process Dictionary once more so merged city names (Ashburn, Dallas, Frankfurt, etc.) are included.

## 3. Configure Input Sources

Input sources are organized into input groups by purpose (for example, different lines or domains).

1. Open the Sources page.
2. Choose a type from the "+" on the input group title row or at the bottom of the source list:
   - URL List: remote text address; fetching follows the system proxy.
   - Local File: local source file (such as `ip.csv` or `ip.txt`).
   - Manual Input: paste an IP, CIDR, or domain list directly.
3. Input group settings are collapsed by default; expand to adjust the IP mode, filter conditions, allowlist/denylist, or duplicate the group. The collapsed state persists across pages.
4. Pick Check All (Traverse) or MICS Sampling as the group IP mode (applies to existing and newly added sources):
   - Check All (Traverse): best for lists of a few hundred to a few thousand entries.
   - MICS Sampling: best for large CIDR ranges to bound scope and runtime.
5. For region prefiltering, enter airport or country codes in Colo Filter (for example `HKG,NRT,SIN,SJC`) with Allowlist or Denylist. Filtering runs locally before sending probes, so process the COLO dictionary first.
6. In a source's "More" menu you can edit, preview, switch the CDN address, or delete it; to change source type, expand More Settings (Type) in the source editor.
7. Click Check & Preview to verify candidate counts. Errors appear under each source; re-check after editing.
8. Click Update & Save Current Group to save; interactions and navigation also auto-save.

Blank lines and `#` comments are skipped automatically; domains resolve to IPs before probing. Example:

```text
1.1.1.1
104.16.0.0/24          # CIDR ranges are expanded automatically
1.1.1.1:2053           # specify a non-standard port
[2606:4700::1]:443     # IPv6 format
```

Common input source issues:

| Symptom | Common cause | What to do |
| --- | --- | --- |
| Preview shows 0 entries | URL returns 404, file is empty, or format is invalid | Confirm the URL in a browser; verify each line is a valid IP, CIDR, or domain |
| URL read failed | Proxy required, certificate error, or rate limited | Check system proxy settings and test the link in a browser |
| 0 entries after adding a COLO filter | Dictionary not processed or invalid region code | Update and process the COLO dictionary, or clear the filter and preview again |
| Start button greyed out | No source enabled, or a task is running/paused | Enable at least one source; finish or stop the active task |

## 4. Configure the Probe Strategy and Error 1034

Probe strategy lives under Settings → Network & Tasks → Probe Strategy.

### Error 1034 and Trace Domain Notes

Cloudflare defines Error 1034 as Edge IP Restricted; see [Cloudflare Error 1034 - Edge IP Restricted](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1034/). It relates to Cloudflare's edge IP validation and can appear for restricted IP space, SaaS provider IP restrictions, or mismatched address mappings.

HTTP status codes and Error 1034 are different concepts. Both 403 and 1034 are **always dropped in stages 2 and 3 without retry and never enter results**, but the default trace URL (`https://speed.cloudflare.com/cdn-cgi/trace`, an official Cloudflare zone) does not trigger your own domain's 1034 rules.

Trace URL recommendations:

- For regular CF domains or Workers: set Trace URL under Stage 2 · Trace & Region to your actual domain's trace endpoint (e.g. `https://your-domain/cdn-cgi/trace`).
- For SaaS preferred domains: set Trace URL to your SaaS domain's trace endpoint (e.g. `https://your-saas-domain/cdn-cgi/trace`).
- Use `https://.../cdn-cgi/trace` only for Trace URL, not Download Speedtest URL.

### Stage Parameter Reference

These are common starting points; authoritative defaults live in [Configuration Reference](./configuration.md):

| Stage | Parameter | Reference value | Notes |
| --- | --- | --- | --- |
| Stage 1 · TCP Filter | Probe port / policy | `443` / Fixed Port | Switch to Source Port First if sources contain non-standard ports (e.g. `:2053`) |
| | TCP Concurrency | `200` desktop / `64` mobile | Lower it on weak routers to avoid NAT table exhaustion |
| | Max TCP Loss Rate | `15%` | With 4 effective samples (5 sent when skipping the first warmup sample), 15% effectively requires 0% loss; raise to `25%` during peak loss if needed |
| Stage 2 · Trace Probe | Source COLO Filter Phase | Precheck / Stage 2 | "Precheck" filters locally before probing; switch to "Stage 2" to filter on the returned trace COLO |
| | Valid Status Code | `200` | Fixed value; filters block pages |
| | Trace Concurrency | default `6` (max `100`) | Raise for faster large-pool scans |
| | Trace URL (Optional) | Empty or `https://your-domain/cdn-cgi/trace` | Fill in your business domain when 1034 IPs slip through |
| Stage 3 · File Speed Test | Download Speedtest URL | Keep default | Default pool includes backup URLs with automatic 429 rotation |
| | Concurrent IPs | `1` (or `1–5`) | `1` avoids sharing local downstream bandwidth |
| | Minimum Download Speed | As needed (e.g. `15` MB/s) | Set to `0` on a first run to measure your link |
| | Stop After Successes | As needed (e.g. `5` or `10`) | Stops once the quota is met |

## 5. Start a Task and View Results

1. Open Dashboard.
2. Confirm the active source group and port policy, with at least one enabled source.
3. Click Start Task.
4. Wait for IP Pool, TCP Latency, and Trace Probe; default Full Mode (`full`) also runs File Speed Test.
5. Open Current Results to inspect COLO, latency, download speed, and actual probe port.
6. Export CSV from Current Results to save results (default `result.csv`).

You can pause, resume, or stop a running task from Dashboard. Stopping keeps completed results.

In Current Results you can filter by IPv4 / IPv6 and country/region, and sort by average speed or trace latency. `403` / `1034` nodes are always dropped and never appear in results; check the Dashboard live event stream (`probe.edge_rejected`, active even when debug logging is off) to inspect rejected IPs.

## 6. Troubleshooting

| Symptom | Common cause | What to do |
| --- | --- | --- |
| Start button greyed out | No enabled source or an active task exists | Enable at least one source; finish or stop the active task |
| IP Pool 0 entries | Errors reported during preview | Fix the URL, file path, or format on Sources |
| Empty after adding a region filter | Allowlist does not match dictionary results | Clear the filter and run once; verify the COLO dictionary is updated and processed |
| No nodes pass TCP | Proxy/TUN enabled, port blocked, or concurrency too high | Use a direct connection; change the port or lower TCP concurrency |
| Trace stage all timeouts/failures | Wrong Trace URL or certificate error | Make sure `https://speed.cloudflare.com/__down` is not in Trace URL; verify self-hosted TLS certs |
| File speed test all failed | Speed test URL returns HTML or is blocked | Revert to the default URL; ensure custom URLs serve a file stream directly |
| Download speed very low | Concurrency shares bandwidth, proxied traffic, or cross-border limits | Set Concurrent IPs to `1` and test directly |
| `403` / `1034` rejections | Node restricted by edge policy | Set Trace URL (and speed test URL if needed) to your real domain, or test a new IP batch |
| Android background test interrupted | Battery optimization or background kill | Allowlist the app under battery optimization / in-app Protection & Permissions |
