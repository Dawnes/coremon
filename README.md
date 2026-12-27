# Coremon

Self-hosted monitoring for Linux machines: VMs, LXC containers and bare metal.
It is intended to be used in homelabs, media centers, local dev environments, and similar.
One master runs the website. Each machine gets a small agent that connects out
to it, so you don't need to open any ports. You see at a glance which machines
need updates or a reboot, which services are down, and which installed
applications have known vulnerabilities. Routers, switches and printers can be
added without an agent: the master pings them and checks their ports.

It can also scan your network for new or vanished devices and list the
well-known ports they answer on, route notifications by event, severity
and time of day to ntfy or Pushover, back itself up, and more.

When a switch goes down, you get one message with the number of devices behind
it instead of one per device. Set **Connected via** on your devices for this.
Coremon suggests these links under **Devices → Map**, from your Proxmox guests
and from switches that announce themselves with LLDP. Mark a device as a
switch with **Edit** to also note which port each device is on, or as an access
point. Coremon can read the ports of such a switch over SNMP (v3 or v2c, read
only); **Network → Topology → Switchports** shows all of them, with a
search, and **Activity → Connectivity** logs when a port goes down, comes back or
changes speed.

The agent can also watch for failing disks, degraded ZFS pools and RAID arrays,
and Proxmox guests without a recent backup. Add these checks on the **Services**
tab of a device; the disk check needs the package `smartmontools` on it.

## Install the master

Create a Debian or Ubuntu LXC (1 core, 512 MB RAM, 2 GB disk is plenty) with
the **nesting** feature enabled. As root:

```bash
apt-get install -y curl
curl -fsSL https://github.com/Dawnes/coremon/releases/latest/download/install-master.sh | sh
```

The script prints the website address and an initial password. Open
`https://<master>:8443`, accept the self-signed certificate warning, sign in as
`admin` and choose a new password. Running the same command again upgrades
the master and keeps its data.

The master needs outbound HTTPS to:

* GitHub (releases)
* Debian and endoflife.date (support dates)
* OSV.dev, NVD, CISA and FIRST (vulnerability data)
* your ntfy server or api.pushover.net, when you use them

The master runs on Debian or Ubuntu. Agents also run on Rocky Linux, AlmaLinux,
RHEL, SLES, openSUSE and Alpine (OpenRC).

To keep the system requirements low: there is no need for a database installation. All 
data is kept in files.

## Add your first device

1. **Devices → List → Add device → Agent → Generate install command.**
2. Run the command as root on the device (it needs `curl`).
3. **Approve** the new device and pick its group: Devices → Cards shows a bar with
   **Review** while a device is waiting, and Devices → List lists them at the top.

Groups are made, renamed and ordered on Devices → Grouping. A
device's name, group and Connected via are changed with **More → Edit** on its
own page, where **More** also has Maintenance and Remove.

For a device without an agent choose **Agentless** and enter its IP address or
DNS name; Settings → General → Ping sets how often it is pinged. An agent with
**Act as remote probe** switched on can check devices the master can't reach.

Any device can have services (its **Services** tab). They are checked from
outside, by the master or by another agent. Services is where you will find many 
useful things.

### The agent on the device

On the device itself (as root, except `status`, `version` and `-h`):

```sh
coremon-agent -h                # all commands and options
coremon-agent status            # running?, version, master, agent ID, report only / lock
coremon-agent restart           # restart and read the config again ("reload" does the same)
coremon-agent stop              # stop it; it starts again at the next boot
coremon-agent version
```

Restart and stop go through the service (systemd or OpenRC). Only one agent 
runs at a time per device.

### Report only, locked on the device

An admin can set a device to **report only** with **More → Report only**: it
keeps reporting, but runs no update checks, installs, reboots or remote
commands until an admin allows changes again.

On critical systems you can lock this on the device itself, so the master can
never switch it off. As root:

```sh
coremon-agent report-lock on      # lock
coremon-agent report-lock off     # remove the lock
coremon-agent report-lock status  # show the current state
```

Or set `"report_only_locked": true` in `/etc/coremon/agent.json` and restart
the agent.

A locked device shows **report locked** in the website. Agent updates still
work and a reinstall keeps the lock. The master can't remove the lock. After
you unlock it on the device, it stays report only until an admin clicks
**More → Allow changes**.

### Console off on the device

To refuse the master's console on a device, as root:

```sh
coremon-agent console off      # refuse console commands
coremon-agent console on       # allow them again (the default)
coremon-agent console status
```

Or set `"console_disabled": true` in `/etc/coremon/agent.json` and restart the
agent. The Console button is then greyed out for that device, and a reinstall
keeps the setting. For security, this setting can only be changed on the agent device.

### Reboot off on the device

To stop Coremon from ever rebooting a device, as root:

```sh
coremon-agent reboot off       # refuse reboots from the master
coremon-agent reboot on        # allow them again (the default)
coremon-agent reboot status
```

Or set `"reboot_disabled": true` in `/etc/coremon/agent.json` and restart the
agent. The Reboot button is then greyed out for that device and the agent
refuses any reboot the master sends; installing updates keeps working, and the
device shows "Reboot required" until someone reboots it by hand. A reinstall
keeps the setting, and only the device itself can change it.

## Updating

**Settings → Updates** shows the available versions. Updating the master runs
three steps you can follow on screen once you click Start: download from
GitHub, verify the release signature, and install (the master restarts, you can sign
in again afterwards).

## Encryption of the data

The master encrypts its settings, its keys and the backups it keeps with a key
that lies outside the data directory: `/etc/coremon-master/data.key`. A new
install makes that key itself.

Never delete or replace the key: without it the master does not start, and its
data cannot be read. A downloaded backup does not need the key, only the
password you chose for it, so it can be restored on another machine.

## Forgot your password for the website?

As root on the master:

```bash
coremon-reset                 # new password for admin
coremon-reset -user <name>    # for another user
```

The new password is shown once and must be changed at the next sign-in.

## License

Coremon is licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE):
free for personal, hobby, educational and non-profit use. Commercial use
requires permission from Dawnes, the developer ([github.com/Dawnes](https://github.com/Dawnes)).

Coremon includes the Go standard library, GoSNMP and the fonts Poppins, Geist
and Geist Mono; see [THIRD-PARTY-NOTICES](THIRD-PARTY-NOTICES). The coastlines on
the sign-in page come from Natural Earth (public domain).

© 2026 Dawnes
