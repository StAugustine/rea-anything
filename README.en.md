<p align="center">
  <img src="web/src/app/icon.svg" width="96" height="96" alt="rea anything icon">
</p>

<h1 align="center">rea anything</h1>

<p align="center">Drop in an app. A few minutes later you get a map of it: what it is made of, where it connects, what permissions it asks for, and what deserves a closer look. Read-only — nothing is ever run.</p>

<p align="center"><a href="README.md">简体中文</a> · <a href="README.en.md">English</a></p>

<p align="center">
  <a href="https://x.com/wquguru"><img src="https://img.shields.io/badge/Follow-@wquguru-000000?style=for-the-badge&logo=x&logoColor=white" alt="Follow @wquguru on X" height="32"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache--2.0-15171C?style=for-the-badge" alt="Apache-2.0 license" height="32"></a>
</p>

<p align="center">⭐ If it helps you, a star helps other people learning reverse engineering find it.</p>

![The analysis page: filters on the left, the evidence map in the middle, live status and the latest findings on the right](docs/screenshots/analysis.png)

Each upload is analyzed **statically** in a throwaway sandbox by [rea](https://github.com/morluto/rea) (Ghidra + JADX) driven by a DeepSeek model. Findings appear on the map as they are found. Results are private to the uploader by default and can be shared publicly on request. For learning and security research only.

The interface is in Chinese for now.

## How long a run takes, and what it costs

Each row is one real run (2026-11-28/29, DeepSeek V4.1 Flash via ZenMux, default settings), exported to [`web/fixtures/jobs/`](web/fixtures/jobs/). One run per format, so read these as examples, not averages. Every run has a hard cap of $0.50.

| Sample | Format | Size | Findings | Time | Cost |
| --- | --- | --- | --- | --- | --- |
| Level (a spirit level from F-Droid) | APK | 1.3 MB | 19 | 2.0 min | $0.020 |
| iSH | IPA | 4.0 MB | 22 | 7.0 min | $0.024 |
| jq 1.7.1 | PE (Windows) | 0.9 MB | 18 | 3.1 min | $0.027 |
| jq | Mach-O (macOS) | 1.6 MB | 13 | 1.6 min | $0.012 |
| jq | ELF (Linux) | 2.2 MB | 15 | 6.0 min | $0.016 |
| hyperfine | deb | 0.6 MB | 17 | 4.3 min | $0.030 |
| Paket Bootstrapper | .NET | 0.1 MB | 19 | 2.6 min | $0.031 |
| Apache Commons Lang 3 | jar | 0.6 MB | 11 | 1.4 min | $0.021 |

## Supported formats

The running site's `/formats` page is authoritative; it reads the backend's list directly.

| Platform | Formats |
| --- | --- |
| Android | APK, plus split packages XAPK and APKS |
| iOS | IPA (for App Store downloads the main binary is encrypted, so only declarations and permissions are read, not code) |
| Windows | PE (EXE, DLL); .NET and single-file .NET apps are read for metadata only; installers MSI, NSIS and Inno Setup (7.1.1 only): files are extracted and the main program analyzed, install scripts are never run |
| macOS | Mach-O, pkg installers, dmg images (HFS+ and APFS, except encrypted ones), `.app` bundles in a zip |
| Linux | ELF, deb, rpm, AppImage |
| Java | jar, war |
| Electron | packaged apps and asar archives |
| Archives | zip, tar, tar.gz, tar.xz, 7z (not password-protected): unpacked, then the main program inside is analyzed |

Recognized but not analyzed: AAB. Uploading one gets an explanation of what to do instead.

## What it looks like

All images come from UI fixtures: real, redacted runs exported to `web/fixtures/jobs/`, not mockups.

| | |
| --- | --- |
| ![Home](docs/screenshots/home.png) | ![Report](docs/screenshots/report.png) |
| Home: the product window shows the latest real public map | Report: a one-line verdict, four counts, the evidence map by lens |
| ![Public gallery, by app](docs/screenshots/gallery.png) | ![App page](docs/screenshots/app.png) |
| Gallery: browse by run or by app, search by code location | App page: why uploads were grouped as one app, and what changed between versions |

- **Every finding cites its source.** The map links each finding to the class, file, function or check it relies on, and draws what was observed differently from what was inferred.
- **Waiting is honest.** The queue estimates time from the kinds of jobs ahead of you; the analysis page shows stages and a time range, never a fake countdown.
- **Grouping by app needs proof.** Uploads count as the same app only when the package name matches *and* they were signed by the same key (APK v2/v3 signatures, verified statically in the sandbox). IPA signatures are not verified, so IPAs are marked unverified and never merged. Rules: [`docs/reports/m22-app-identity.md`](docs/reports/m22-app-identity.md).

## FAQ

<details>
<summary>How is this different from MobSF?</summary>

[MobSF](https://github.com/MobSF/Mobile-Security-Framework-MobSF) is more mature. It does static *and* dynamic analysis and checks mobile apps against a broad rule set, so its results are deterministic and repeatable. rea anything does no dynamic analysis and has nothing like that rule coverage. It covers more formats (desktop programs, Linux packages, installers), and a model writes the findings in plain language with links to where each one came from. Use it to understand an app as a whole before deciding where to dig. For a compliance checklist, use MobSF.
</details>

<details>
<summary>Why not just use jadx or Ghidra?</summary>

They are the engines underneath. For reading code yourself, renaming types and following call chains, they are far better. rea anything does the first pass for you — what is in there, what it talks to, what it asks for — and every finding names a class, file or function so you can check it in jadx or Ghidra.
</details>

<details>
<summary>How is this different from VirusTotal?</summary>

VirusTotal answers "is this malicious?" with verdicts from dozens of antivirus engines and sandboxes, and uploaded files are shared with the security community. rea anything gives no malware verdict and never hands the original file to anyone: only the uploader and the sandbox can access it, and it is deleted when it expires.
</details>

<details>
<summary>Can I trust what the model writes?</summary>

Not blindly. Each finding is marked observed or inferred and links to the code location it cites; check important conclusions against the source yourself. Model output is validated against a fixed schema and redacted on the server before it is stored, and it can never make the platform run a command.
</details>

<details>
<summary>Can I analyze someone else's app?</summary>

The platform only does static analysis, for learning and security research. It is up to you to make sure that is allowed by your local law and the software's license. Cracking requests (bypassing licensing, removing DRM, keygens, patches) are not served, and such contributions are not accepted. See the [terms](docs/legal/terms.md) and the boundaries below.
</details>

<details>
<summary>Can I use my own model key?</summary>

Yes. If the deployment sets `REA_KEY_SEAL_SECRET`, the queue page offers to switch to your own ZenMux key. The job then moves to a separate lane and stops using the platform's budget. The key is used for that one run only, stored encrypted, removed once the run takes it, and never written to logs, results or error messages.
</details>

## Boundaries

These are design constraints, not a to-do list:

- **Static analysis only.** Uploaded samples are never executed or debugged. The sandbox allows static tools only; any other tool call is rejected at a proxy.
- **No cracking.** No license or payment bypass, DRM removal, keygens, patch generation or AV evasion. Such requests and contributions are declined.
- **Original files are never published.** Only the uploader and the sandbox can access them, and they are deleted on expiry.
- **Results are private by default.** Publishing is the uploader's choice. Results are redacted before they are stored (keys, tokens, private keys, certificates, email addresses and phone numbers; network addresses the program contains, private ones included, are kept as-is). Anything the rules do not recognize stays, so review before you publish.
- **Reports and takedowns.** Any public report can be taken down, and a taken-down file cannot be published again. See [`SECURITY.md`](SECURITY.md) and [`docs/legal/report-process.md`](docs/legal/report-process.md).

## Run it locally

You need Docker, Go, Node.js with pnpm, `jq`, `curl`, and a [ZenMux](https://zenmux.ai) API key. Building the sandbox image downloads Ghidra; the image is about 3.2 GB, so make sure you have 15 GB or more of free disk.

```sh
docker build -f runner/Dockerfile -t rea-runner .

export ZENMUX_API_KEY=...
export REA_DATA_DIR="$PWD/data"
docker compose up -d --build
```

Open <http://localhost:3000> and drop a file in. To check the whole pipeline in one command (upload → live findings → report → publish → takedown → delete), run the end-to-end script against an open-source app from F-Droid. It calls the model once, for about $0.02:

```sh
tools/fetch-samples.sh --only apk
tools/e2e.sh samples/apk/org.woheller69.level_35.apk
```

The local compose setup uses hardened runc, which is fine for development. Before accepting untrusted uploads from others, move the sandbox to a separate machine running gVisor; see [`docs/deploy.md`](docs/deploy.md) (Chinese). The full list of environment variables is in the [Chinese README](README.md#本地跑起来) and [`compose.yaml`](compose.yaml).

UI work needs neither the model nor Docker: `tools/shots.sh` replays fixtures through a fake API, screenshots every page at 1440 and 390 px in headless Chromium, and checks overflow, map overlap, keyboard reach, contrast and reduced motion.

## How it works

```
upload → validate → private local storage → queue → worker starts a sandbox → rea static analysis
       → redact → store (private by default) → [uploader publishes] → cacheable public page
```

- The sandbox container runs as non-root on a read-only root filesystem with all capabilities dropped, with limits on CPU, memory, processes and wall time, and is destroyed when the job ends.
- The sandbox network has no exit except a proxy that allows only the model API.
- Model output is data, not instructions: findings go through a fixed-schema tool and are validated and redacted again on the server before storage.
- Token usage is billed at every step; whichever of the per-run, daily or total cap is hit first stops the container, keeping the findings so far.

## Contributing and status

Design principles and conventions are in [`AGENTS.md`](AGENTS.md) (Chinese), and how to contribute in [`CONTRIBUTING.md`](CONTRIBUTING.md). Run `tools/check.sh` before committing.

Under development, not yet publicly deployed. The legal texts are drafts that no lawyer has reviewed. The code is released under the Apache-2.0 license, see [`LICENSE`](LICENSE). The license covers this repository's code only. It does not cover rea, dsh, Ghidra or JADX, which are downloaded when the image is built, and it does not cover uploaded files or analysis results.
