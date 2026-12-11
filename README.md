# Coremon

Self-hosted monitoring for a fleet of Linux devices: VMs, LXC containers or bare metal. 
A web dashboard shows which devices have updates, security updates, pending reboots and known vulnerabilities in their
applications.

Coremon has two parts: the **master** (the website, one per environment) and
the **agent** (one per device). Agents connect out to the master, so no open
ports including SSH are needed on your devices.

Devices without an agent, such as routers, switches and printers, can be added
as **agentless** devices: the master itself pings them and checks their services
(TCP ports such as SSH, HTTPS or SMTP) to show whether they are up.

The network the devices are in can be monitored, for example when new unknown devices show up or suddenly go offline.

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

The master needs outbound HTTPS to GitHub (releases), Debian and
endoflife.date (support dates) and OSV.dev, NVD, CISA and FIRST
(vulnerability data), and to your ntfy server or api.pushover.net when
those notifications are on. The master itself runs on Debian or Ubuntu; agents also
run on Rocky Linux, AlmaLinux, RHEL, SLES, openSUSE and Alpine (with OpenRC:
the agent then runs under supervise-daemon).

## Add your first device

1. **Devices → List → Add device → Agent → Generate install command.**
2. Run the command as root on the device (it needs `curl`).
3. **Approve** the new device and pick its group: Devices → Cards shows a bar with
   **Review** while a device is waiting, and Devices → List lists them at the top.

Groups are made, renamed and ordered with **Groups** on the Devices → List page. A
device's name, group and Connected via are changed with **More → Edit** on its
own page, where **More** also has Maintenance and Remove.

For a device without an agent choose **Agentless** instead and enter its name and its IP
address or DNS name. Settings → General → Ping sets how often it is pinged; its services are added
on the device's Services tab. **Checked by** chooses who checks it: the master, or
an agent (0.3.9 or later) on another system that can reach it. Only agents an admin
switched on with **Act as remote probe** (Remote probe section of the agent's device
page; off by default) are offered; it can be switched off again once no device is
checked by it. A device whose agent is offline shows as unknown, not down.

A device can have services too (its **Services** tab): they are
checked from outside by the master or by another agent, never by its own agent. 

### The agent on the device

On the device itself (as root, except `status`, `version` and `-h`):

```sh
coremon-agent -h                # all commands and options
coremon-agent status            # running?, version, master, agent ID, report only / lock
coremon-agent restart           # restart and read the config again ("reload" does the same)
coremon-agent stop              # stop it; it starts again at the next boot
coremon-agent version
```

Restart and stop go through the service (systemd or OpenRC); stop leaves
autostart as it is. Only one agent runs at a time: starting a second one stops
with "coremon-agent is already running".

### Report only, locked on the device

An admin can set a device to **report only** with **More → Report only**: it
keeps reporting, but runs no update checks, installs, reboots or remote
commands until an admin allows changes again. On critical systems, where Coremon should not make any changes: to make sure the master can
never switch the report-only state off, lock it on the device itself, as root, in either of two ways:

* With the agent's command, which also restarts the agent:

  ```sh
  coremon-agent report-lock on      # lock
  coremon-agent report-lock off     # remove the lock
  coremon-agent report-lock status  # show the current state
  ```

* By hand: set `"report_only_locked": true` in `/etc/coremon/agent.json`
  (`false` is the default), then restart the agent with
  `systemctl restart coremon-agent` (OpenRC: `rc-service coremon-agent restart`).
  The setting is read when the agent starts.

A locked device tells the master and the master sets it to
report only, shows **report locked** on its card, in Devices → List and on its
page, and offers no **Allow changes**. Agent updates from the master
still work, as for any report-only device, and a reinstall keeps the lock. The master can't remove the lock. After
the lock is removed via the commandline on the device, the device stays report only until an admin chooses
**More → Allow changes**.

## Updating

**Settings → Updates** shows the available versions. Updating the master runs
three steps you can follow on screen once you click Start: download from
GitHub, verify the release signature, and install (the master restarts; sign
in again afterwards). Agents are updated per device or per group.

**Test builds**: signed versions placed by hand in
`/var/lib/coremon-master/testbuilds/<core|master>/<version>/<os>-<arch>/`
(binary plus `.sig`, signed with the same release key) are offered there too,
marked "test build". The signature is checked as for any release, they are
never removed by the version index, and a master test build is installed
without a download.

## Forgot a password?

As root on the master:

```bash
coremon-reset                 # new password for admin
coremon-reset -user <name>    # for another user
```

The new password is shown once and must be changed at the next sign-in.

## Building from source

Not needed for normal use: the install command above uses the signed releases.

```bash
go test ./...
./build.sh agent 0.0.1     # signed agent build in dist/ (needs keys/signing.key)
./build.sh master 0.0.1    # signed master package in dist/
```

## License

Coremon is licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE):
free for personal, hobby, educational and non-profit use. Commercial use
requires permission from Dawnes, the developer ([github.com/Dawnes](https://github.com/Dawnes)).

Coremon includes the Go standard library and the fonts Poppins, Geist and
Geist Mono; see [THIRD-PARTY-NOTICES](THIRD-PARTY-NOTICES). The coastlines on
the sign-in page come from Natural Earth (public domain).

© 2026 Dawnes, the developer
