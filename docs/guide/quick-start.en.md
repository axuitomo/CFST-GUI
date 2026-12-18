# Quick Start

[简体中文](./quick-start.md) | **English**

This guide covers only the four most common steps before a speed test: set the export directory, process the COLO dictionary, configure input sources, and start the test.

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

The COLO dictionary only needs to be processed first when source COLO prechecking, country/COLO filtering, or MICS sampling requires region mapping. "Unmatched" in the status only means some GEOFEED rows currently have no derived COLO; it does not indicate a probe failure.

Desktop, WebUI, and Android check the COLO dictionary once on every startup: if any of the three local COLO files (Combined / IPv4 / IPv6) is missing or unreadable, it is rebuilt automatically (rebuilt locally when GEOFEED already exists, otherwise fetched online). Failures are only logged and mentioned in the next probe result notice; probing itself is not affected.
Installations that already have an older dictionary should run Update Dictionary once more after upgrading: only the merged locations contains city names such as Ashburn, Dallas, and Frankfurt; with old files these spellings fall back to "Unmatched".

## 3. Configure Input Sources

1. Open the Sources page.
2. Choose a type from the "+" on the input group title row or at the bottom of the source list, then fill in the corresponding content:
   - URL List: enter a remote text address.
   - Local File: choose a local source file.
   - Manual Input: paste an IP, CIDR, or domain list directly.
3. Input group settings are collapsed by default; the summary shows the IP mode, COLO filter, and source count. Expand it to adjust the mode, filter conditions, allowlist/denylist, or duplicate the current group. The collapsed state is remembered across pages.
4. Choose Check All (Traverse) or MICS Sampling as the input group IP mode; it applies uniformly to existing and newly added sources in the group. In a source's "More" menu you can edit, preview, switch the CDN address, or delete the source. To change the source type, expand More Settings (Type) in the source editor. Process the COLO dictionary first before using region filters.
5. Click Check & Preview to confirm the candidate count. Reasons for missing content, malformed links, and read failures are shown under the corresponding source; re-check after modifying content.
6. Click Update & Save Current Group to save; the page also auto-saves on interaction and when leaving. To configure a similar scenario, use Duplicate & Edit and modify the copy while keeping the original group.

Input sources automatically skip blank lines and `#` comments; domains are resolved to IPs before probing.

## 4. Run the Speed Test

1. Open Dashboard.
2. Confirm the current source group is correct and at least one source is enabled.
3. Click Start Task.
4. Wait for the task to finish IP Pool, TCP Latency, and Trace Probe in order; if set to Full Mode, it continues with the File Speed Test.
5. Open Current Results to view results, COLO, latency, download speed, and the actual probe port.
6. To keep the results, export CSV from Current Results; the file is written to the export directory set earlier.

While a task is running you can pause or resume it on Dashboard. If a task is currently running or paused, finish, resume, or stop it before starting a new task.
