# Coremon

[![ci](https://github.com/Dawnes/coremon/actions/workflows/ci.yml/badge.svg)](https://github.com/Dawnes/coremon/actions/workflows/ci.yml)
[![License: PolyForm Noncommercial](https://img.shields.io/badge/license-PolyForm%20Noncommercial-blue.svg)](LICENSE)

> See how your servers and network are doing, and hear about it once when something happens.

Self-hosted monitoring for homelabs, media centers, local dev environments and
similar. One master runs the website. Each Linux machine gets a small agent that
connects out to it, so you don't need to open any ports. Routers, switches,
printers and other devices are added without an agent.

There is no database to install: all data is kept in files, and 1 core with
512 MB of memory is plenty.

[Install](#install) · [Add your first device](#add-your-first-device) · [Releases](https://github.com/Dawnes/coremon/releases)

## What it does

**Your devices**

| | |
|---|---|
| **At a glance** | Every VM, container, server and network device as a card or in a list, with its state, and filters for what needs attention. |
| **Updates** | Which machines have updates or need a reboot. Install them from the website, on one machine or many at once. |
| **Vulnerabilities** | Which installed applications and packages have known vulnerabilities, and which of those are being exploited. |
| **Support dates** | When the operating system of each machine runs out of support. |
| **Applications** | What is installed where, with version and ports, for example Docker, PostgreSQL or Jellyfin. |

**Checks**

| | |
|---|---|
| **Services** | Ping, ports, websites, certificates and DNS, checked by the master or by another agent. |
| **Passive Push** | Let a backup job or script call Coremon. You get a message when the call stays away. |
| **Resources** | Disk space, memory and CPU, with graphs. |
| **Disks and storage** | Failing disks (SMART), degraded ZFS pools and RAID arrays. |
| **Proxmox** | Guests that are not running, and guests without a recent backup. |
| **UPS** | State and battery charge, through NUT. |

**Your network**

| | |
|---|---|
| **Map** | What is connected to what. Coremon even suggests connections itself, from your Proxmox guests and your switches. |
| **Switch ports** | Every port of your switches, its speed and what is plugged into it, read over SNMP and LLDP. |
| **Connectivity log** | When a port goes down, comes back or changes speed, and how long it was down. |
| **Network scan** | New and vanished devices on your network, and the well-known ports they answer on. |

**Messages**

| | |
|---|---|
| **One outage, one message** | When a device goes down, you get one message with the number of devices affected, not one for each of them. |
| **To where you want them** | ntfy, Pushover, webhooks, or the Coremon Receiver, a small app for the Windows system tray. |
| **Your rules** | Choose per event, severity, device and time of day who gets what. |

**Safe to use**

| | |
|---|---|
| **Sign-in** | Administrators and read-only users, with two-factor authentication. |
| **Encrypted** | Settings, keys and backups are encrypted on disk. |
| **Signed releases** | The master only installs an update when its signature is valid. |
| **You stay in control** | An audit log of who did what. On the machine itself you can block changes, the console or reboots, and the master can't undo that. |
| **Backups** | Coremon backs itself up. A downloaded backup can be restored on another machine. |

## What it works with

| | |
|---|---|
| **Master** | Debian and Ubuntu, for example in an LXC container on Proxmox |
| **Agent** | Debian, Ubuntu, Rocky Linux, AlmaLinux, RHEL, SLES, openSUSE and Alpine |
| **Processor** | amd64 and arm64 |
| **Switches** | Any switch with SNMP v3 or v2c. Tested with MikroTik, UniFi and TP-Link. Coremon only reads, it changes nothing on the switch. |
| **Receiver** | Windows (fully optional alerter in your system tray)|

## Install

Create a Debian or Ubuntu container (minimum: 1 core, 512 MB RAM, 2 GB disk) with the
**nesting** feature enabled. As root:

```bash
apt-get install -y curl
curl -fsSL https://github.com/Dawnes/coremon/releases/latest/download/install-master.sh | sh
```

The script prints the website address and an initial password. Open
`https://<master>:8443`, accept the warning about the self-signed certificate,
sign in as `admin` and choose a new password.

<details>
<summary>What the master connects to on the internet</summary>

* GitHub (releases)
* Debian and endoflife.date (support dates)
* OSV.dev, NVD, CISA and FIRST (vulnerability data)
* your ntfy server, api.pushover.net or your webhooks, when you use them

</details>

## Add your first device

1. Choose **Devices → List → Add device → Agent → Generate install command.**
2. Run the command as root on the device (it needs `curl`).
3. **Approve** the new device and pick its group. Devices → Cards shows a bar
   with **Review** while a device is waiting.

For a device without an agent, choose **Agentless** and enter its IP address or
DNS name.

**Then try this:**

* **Services** tab of a device: add checks. The disk check needs the package
  `smartmontools` on the device.
* **Devices → Map**: accept the suggested connections. Coremon needs them to send
  one message per outage.
* **More → Edit** on a switch: mark it as a switch, then choose **Set up SNMP** to
  see its ports.
* **Settings → Notifications**: choose where messages go.
* **Act as remote probe** on an agent: let it check devices the master can't reach.

## Updating

**Settings → Updates** shows the available versions and installs them. The master
downloads the update from GitHub, checks its signature, installs it and restarts.

Running the install command again also updates the master and keeps its data.

## On the device itself

```sh
coremon-agent status       # is it running, version, master, locks
coremon-agent restart      # restart and read the config again
coremon-agent stop         # stop it until the next boot
coremon-agent -h           # all commands and options
```

You can limit what the master may do on a device. Run these as root; add `off` or
`on` as shown, or `status` to see the current state. A reinstall keeps the setting.

| Command | What it does |
|---|---|
| `coremon-agent report-lock on` | The device only reports: no update checks, installs, reboots or remote commands. |
| `coremon-agent console off` | Refuses console commands from the master. |
| `coremon-agent reboot off` | Refuses reboots from the master. Installing updates keeps working. |

These can only be changed back on the device, not from the website. Agent updates
always keep working.

<details>
<summary>More about these settings</summary>

* The same settings in `/etc/coremon/agent.json` are `"report_only_locked"`,
  `"console_disabled"` and `"reboot_disabled"`, each `true` or `false`. Restart the
  agent after a change.
* An administrator can also set **More → Report only** in the website. That can be
  undone there, the lock on the device can't.
* After you remove the lock on the device, it stays report only until an
  administrator clicks **More → Allow changes**.

</details>

## Good to know

**Keep the key.** The master encrypts its data with
`/etc/coremon-master/data.key`. Never delete or replace that file: without it the
master does not start and its data cannot be read. A downloaded backup only needs
the password you chose for it.

**Forgot your web logon password?** As root on the master:

```bash
coremon-reset                 # new password for admin
coremon-reset -user <name>    # for another user
```

The new password is shown once and must be changed at the next sign-in.

## License

[PolyForm Noncommercial License 1.0.0](LICENSE): free for personal, hobby,
educational and non-profit use. Commercial use requires permission from Dawnes,
the developer ([github.com/Dawnes](https://github.com/Dawnes)).

Coremon includes the Go standard library, GoSNMP and the fonts Poppins, Geist and
Geist Mono; see [THIRD-PARTY-NOTICES](THIRD-PARTY-NOTICES). The coastlines on the
sign-in page come from Natural Earth (public domain).

© 2026 Dawnes
