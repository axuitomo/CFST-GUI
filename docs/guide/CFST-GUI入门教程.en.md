# CFST-GUI Beginner Guide

[简体中文](./CFST-GUI入门教程.md) | **English**

This guide introduces the basic speed test workflow and common settings of CFST-GUI (repository: [https://github.com/axuitomo/CFST-GUI](https://github.com/axuitomo/CFST-GUI)), including the export directory, COLO dictionary, input sources, probe strategy (with an explanation of Error 1034), parameter reference, running tasks, and troubleshooting. For a minimal checklist, see [Quick Start](./quick-start.en.md).

## Probe Stages

A complete probe task goes through the following four stages in order:

| Stage       | Main processing                                                                              |
| ----------- | -------------------------------------------------------------------------------------------- |
| IP Pool     | Skips comments, expands CIDR ranges, resolves domains, deduplicates, and applies MICS sampling according to configuration |
| TCP Latency | Filters out high-latency or high-loss nodes and keeps candidates in ascending RTT order      |
| Trace Probe | Requests `/cdn-cgi/trace` and validates the HTTP status code, the actual COLO region code returned, and Error 1034 |
| File Speed Test | Runs download tests on nodes that passed the trace stage and records download speed (Full Mode only) |

## 1. Set the Export Directory

1. Open the Settings page.
2. Expand Export Settings.
3. Under Export Directory, click Select Directory and choose the directory used to save CSV files, speed test files, and debug logs.
4. Adjust File Name as needed; the default export file is `result.csv`.
5. Save the configuration.

Desktop and WebUI use a regular file directory; Android uses a system SAF-authorized directory. After clearing the export directory, the app falls back to the default export location.

## 2. Process the COLO Dictionary

1. Open the Settings page.
2. Expand COLO Dictionary under General.
3. Click Update Dictionary to fetch Cloudflare GEOFEED and auxiliary mapping sources; locations merges the primary source with backup naming sources (city names such as Ashburn and Dallas) into one file, covering same-airport town spellings.
4. After the update finishes, click Process Dictionary to generate three local COLO files: Combined, IPv4, and IPv6.
5. In the same section, confirm that the GEOFEED, Combined, IPv4, and IPv6 row counts and the update time have refreshed.

The COLO dictionary only needs to be processed first when source COLO prechecking, country/COLO filtering, or MICS sampling requires region mapping. Clicking Update Dictionary alone does not take effect; you must also click Process Dictionary.

| Item        | Meaning                                                                     |
| ----------- | --------------------------------------------------------------------------- |
| GEOFEED     | Row count of the raw IP range table                                         |
| Combined    | Merged COLO mapping (includes IPv4 and IPv6)                                |
| IPv4 / IPv6 | Row counts split by address family                                          |
| Unmatched   | GEOFEED rows that currently have no derived COLO; does not indicate a probe failure |
| Updated     | Time of the last processing                                                 |

Desktop, WebUI, and Android check the COLO dictionary once on every startup: if any of the three local COLO files (Combined / IPv4 / IPv6) is missing or unreadable, it is rebuilt automatically (rebuilt locally when GEOFEED already exists, otherwise fetched online). Failures are only logged and mentioned in the next probe result notice; probing itself is not affected.

Installations that already have an older dictionary should run Update Dictionary and Process Dictionary once more after upgrading: only the merged locations contains city names such as Ashburn, Dallas, and Frankfurt; with old files these spellings fall back to "Unmatched".

## 3. Configure Input Sources

Input sources are managed as "input groups"; you can create independent groups by purpose (for example, different network lines or different domains).

1. Open the Sources page.
2. Choose a type from the "+" on the input group title row or at the bottom of the source list, then fill in the corresponding content:
   - URL List: enter a remote text address. Fetching follows the system proxy; the list is fetched when a task starts.
   - Local File: choose a local source file (such as `ip.csv` or `ip.txt`).
   - Manual Input: paste an IP, CIDR, or domain list directly.
3. Input group settings are collapsed by default; the summary shows the IP mode, COLO filter, and source count. Expand it to adjust the mode, filter conditions, allowlist/denylist, or duplicate the current group. The collapsed state is remembered across pages.
4. Choose Check All (Traverse) or MICS Sampling as the input group IP mode; it applies uniformly to existing and newly added sources in the group:
   - Check All (Traverse): suitable for lists of a few hundred to a few thousand entries, checked one by one in order.
   - MICS Sampling: suitable for CIDR ranges containing many IPs; controls the test scope and duration through sampling.
5. For region prefiltering, enter airport codes or country codes in Colo Filter (such as `HKG,NRT,SIN,SJC`) and use it with Allowlist or Denylist. Filtering runs against the local COLO dictionary before any network request, so process the COLO dictionary first.
6. In a source's "More" menu you can edit, preview, switch the CDN address, or delete the source; to change the source type, expand More Settings (Type) in the source editor.
7. Click Check & Preview to confirm the candidate count. Reasons for missing content, malformed links, and read failures are shown under the corresponding source; re-check after modifying content.
8. Click Update & Save Current Group to save; the page also auto-saves on interaction and when leaving. To configure a similar scenario, use Duplicate & Edit and modify the copy while keeping the original group.

Input sources automatically skip blank lines and `#` comments; domains are resolved to IPs before probing. Manual input example:

```text
1.1.1.1
104.16.0.0/24          # CIDR ranges are expanded automatically
1.1.1.1:2053           # specify a non-standard port
[2606:4700::1]:443     # IPv6 format
```

Common input source issues:

| Symptom                          | Common cause                                                | What to do                                                   |
| -------------------------------- | ----------------------------------------------------------- | ------------------------------------------------------------ |
| Preview shows 0 entries          | URL returns 404, file is empty, or format is invalid        | Confirm the URL is reachable in a browser; check that each line is a valid IP, CIDR, or domain |
| URL read failed                  | Proxy required, certificate error, or rate limited          | Check the system proxy settings; test the link in a browser first |
| 0 entries after adding a COLO filter | Dictionary not processed or region code entered incorrectly | Update and process the COLO dictionary first; or clear the filter and preview again |
| Start button greyed out          | No source enabled, or a task is already running/paused      | Enable at least one source; finish or stop the current task first |

## 4. Configure the Probe Strategy and Error 1034

The probe strategy is under Probe Strategy in Network & Tasks on the Settings page.

### Error 1034 and Trace Domain Notes

Cloudflare officially defines Error 1034 as Edge IP Restricted; see: [Cloudflare Error 1034 - Edge IP Restricted](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1034/). It is related to Cloudflare's edge IP validation mechanism and can appear in scenarios such as restricted IP space, SaaS provider IP restrictions, or mismatched address mappings.

Under certain carrier egress, routing paths, or target domain configurations, some users may be more likely to see 1034 from nodes in certain regions (for example, `NRT` on some China Telecom paths). This is an observation in a specific network environment; it is not a general cause of 1034, nor does it mean all `NRT` nodes are affected.

Note that the HTTP status code and the "1034" shown on the error page are not the same concept. The status code filter checks the HTTP response status; 1034 is a Cloudflare error number. When troubleshooting, judge by combining the result comment, the trace response, and the actual business domain — do not equate status code `200` with "the business request will not be restricted".

Different trace domains may produce different results; common reasons include:

- Validation policy differences: edge validation rules may differ between a native zone (CF Zone) and Cloudflare for SaaS (custom hostname / fallback origin). In practice, native zones are relatively more likely to hit 1034, while SaaS domains usually trigger it less often.
- Default trace address differences: the trace address derived by default is `https://speed.cloudflare.com/cdn-cgi/trace`, which belongs to an official zone and may not trigger the business-side 1034 restriction during testing. As a result, some IPs pass the trace on `speed.cloudflare.com` but may return 1034 when actually accessing their domain or `cloudflare.com`.

Trace URL recommendations:

- For regular CF domains or Workers: enter the trace URL of the actual business domain (such as `https://your-domain/cdn-cgi/trace`) in Trace URL under Stage 2 · Trace & Region, so that the trace stage filters out IPs returning 1034 for the target domain.
- For SaaS preferred domains: enter the trace URL of the corresponding SaaS domain (such as `https://your-saas-domain/cdn-cgi/trace`) in Trace URL. In typical scenarios, the number of usable IPs that pass may be higher than for regular CF domains.
- Use `https://.../cdn-cgi/trace` only for Trace URL; do not enter it in the Download Speedtest URL field below.

### Stage Parameter Reference

The values below are common starting points; adjust them to your local network environment and target domain:

| Stage                  | Parameter                     | Reference value                                   | Notes                                                        |
| ---------------------- | ----------------------------- | ------------------------------------------------- | ------------------------------------------------------------ |
| Stage 1 · TCP Filter   | Probe port / policy           | `443` / Fixed Port                                | If sources contain non-standard ports (such as `:2053`), switch to Source Port First |
|                        | TCP Concurrency               | `200` on desktop / `64` on mobile                 | On routers with weak performance, high concurrency may exhaust the NAT table and cause many timeouts; lower it if needed |
|                        | Max TCP Loss Rate             | `15%`                                             | With 4 probes sent, a 15% cap is effectively 0% loss; during peak hours with heavy loss you may temporarily raise it to `25%` |
| Stage 2 · Trace Probe  | Source COLO Filter Phase      | Precheck / Stage 2                                | "Precheck" filters using the local dictionary before sending packets; to filter by the actual COLO returned in the trace response, switch to "Stage 2" |
|                        | Valid Status Code             | `200`                                             | Validates normal responses and drops block pages            |
|                        | Trace URL (Optional)          | Empty, or `https://your-domain/cdn-cgi/trace`     | Uses the official trace address by default; fill in the actual business domain when 1034 IPs slip through |
| Stage 3 · File Speed Test | Download Speedtest URL      | Keep default                                      | Uses the official download stream by default; you may enter a self-hosted address that returns a file stream |
|                        | Concurrent IPs                | `1` (or `1–5`)                                    | `1` avoids multiple IPs sharing local downstream bandwidth; values above `1` share bandwidth, so per-IP speed may read low |
|                        | Minimum Download Speed        | As needed (for example `15` MB/s)                 | For a first run, set it to `0` to learn your bandwidth; once a threshold is set, IPs below it stop downloading early to save time |
|                        | Stop After Successes          | As needed (for example `5` or `10`)               | Ends the task automatically once the target count is reached, without scanning the whole candidate pool |

## 5. Start a Task and View Results

1. Open Dashboard.
2. Confirm the current source group and port policy are correct, and that at least one source is enabled.
3. Click Start Task.
4. Wait for the task to finish IP Pool, TCP Latency, and Trace Probe in order; if set to Full Mode, it continues with the File Speed Test.
5. Open Current Results to view results, COLO, latency, download speed, and the actual probe port.
6. To keep the results, export CSV from Current Results; the file is written to the export directory set earlier (default file name `result.csv`).

While a task is running you can pause, resume, or stop it on Dashboard. Stopping a task keeps the results already completed. If a task is currently running or paused, finish, resume, or stop it before starting a new task.

At the top right of Current Results you can filter by IPv4 / IPv6 and sort by average speed or trace latency. When reviewing results, pay attention to the COLO airport code (such as `HKG`, `NRT`, `SJC`) and the comment column; if `403` or `1034` nodes are kept, the explanation appears in the comment.

## 6. Troubleshooting

| Symptom                          | Common cause                                             | What to do                                                   |
| -------------------------------- | -------------------------------------------------------- | ------------------------------------------------------------ |
| Start button greyed out          | No source enabled or an unfinished task exists           | Enable at least one source; finish or stop the current task first |
| IP Pool 0 entries                | Errors already reported during preview                   | Go back to Sources and fix the URL, file path, or input format |
| Empty after adding a region filter | Allowlist does not match dictionary results            | Clear the filter and run once; confirm the COLO dictionary has been updated and processed |
| No nodes pass the TCP stage      | Proxy/TUN mode enabled, port blocked, or concurrency too high | Use a direct connection while probing (disable proxy TUN mode); change the port or lower TCP concurrency |
| Trace stage all timeouts or failures | Wrong Trace URL or domain certificate error          | Check that `https://speed.cloudflare.com/__down` was not entered as Trace URL by mistake; check the SSL certificate of the self-hosted domain |
| File speed test all failed       | Speed test URL returns HTML or is blocked                | Switch back to the default address; make sure the custom address returns a file stream directly |
| Download speed noticeably low    | Concurrency shares bandwidth, traffic goes through a proxy, or cross-border links are limited | Set Concurrent IPs to `1` and stay direct; for West US nodes (such as `LAX`/`SJC`) at peak hours, around `15–30 MB/s` single-thread is usually limited by the link itself |
| `403` / `1034` appears           | Node restricted by edge policy                           | Point the Trace URL (and the speed test URL if needed) to the actual business domain, or get a new batch of IPs and re-test |
| Android background test interrupted | System battery saving policy or background reclamation | Add the app to the battery optimization allowlist in system settings or in-app Protection & Permissions, and lock the background task |
