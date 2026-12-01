# RS-109M AIS Net Locator – configuration tools

Tools and documentation to configure the [RS-109M](https://opcenter.de/pub/Boot/RS_109M_manual.pdf) "Net Locator" AIS buoy
(name, MMSI, transmit interval, ship type, call sign, dimensions) **for both the original firmware and the newer units**
that ship with the "RS-109MN" configuration software.

> **New units rejecting the old tool?** If your buoy answers `ER` and the original `rs109m.py` reports
> `Could not initialize with password`, you have the newer firmware. This fork supports it, see
> [Older and newer firmware](#older-and-newer-firmware-command-header-byte).

## Supported units

| Buoy / configuration software                          | Command header | Status in this repo |
|--------------------------------------------------------|----------------|---------------------|
| Original RS-109M, "RS_10xM_SETTING" / "ST-109M" 1.7–1.9 | `0x59`         | supported (protocol documented by the original author) |
| Newer RS-109M, "RS-109MN" software V1.03 (2025)        | `0x28`         | supported: init, read and write verified on a real unit |

The command header is detected automatically: the tools try the newer one first and fall back to the older one.

## Tools in this repo

| Tool | What it is | State |
|------|------------|-------|
| [`rs109m.py`](rs109m.py) | Command line tool in Python 3 (needs `pyserial`) | verified on a new-firmware unit (read + write) |
| [`app/`](app/) | Desktop app (Wails 3, Go + Svelte) with a guided workflow and a log of configured buoys | verified on a new-firmware unit (read + write); the protocol layer is also unit-tested against a simulated buoy |
| [`app/cmd/rs109cli`](app/cmd/rs109cli) | Single-file command line tool in Go, same core as the app | same core as the app (verified through it); the command line front end itself is not yet tested on hardware |

### Desktop app (RS-109M Configurator)

A friendlier alternative to the manufacturer's Windows program, built with [Wails 3](https://v3.wails.io/) (Go
backend, Svelte interface). Works with the old and the new firmware.

[![RS-109M Configurator: configure tab](images/app_configure.png)](images/app_configure.png)

#### How to use it

1. Plug in the USB-serial adapter. The serial port is detected automatically (the CH340/CP210x/FTDI/PL2303 adapters
   are listed first). Press **Read buoy** to load the current values, or just fill in the fields you want to set.
2. Edit the form. Modified fields are highlighted, invalid values are flagged as you type, and the bottom bar counts
   the pending changes. **Undo changes** goes back to what the buoy had.
3. Press **Write to buoy**. A dialog tells you when to **switch the buoy off and on again**; the app waits, connects
   inside the ~90 s power-up window, reads, writes, verifies and shows a before/after table.
4. Open the **Registry** tab to see every buoy you configured. For the next buoy of a series press **Next buoy**.

#### Interface tour

| Area | What it does |
|------|--------------|
| **Connection** (left) | serial port selector with auto-detection, *Read buoy*, a short how-to, and an *Advanced* section for the access password (set / clear) |
| **Form** (centre) | *Identification* (name, MMSI, call sign, ship type), *Transmission* (interval 30 s – 10 min), *Dimensions* (A/B/C/D with live length and beam) and *Unit data* (vendor id, model, serial). The name field suggests the next name of the series |
| **Action bar** (bottom) | change counter, *Undo changes*, *Write to buoy* (disabled until there is a valid change) |
| **Progress dialog** | Connect → Read → Write → Verify, elapsed time, attempts and what the buoy answers, with a plain-language explanation and a retry button when something fails |
| **Registry tab** | *Devices* (one row per MMSI) and *History* (every operation with before/after details, firmware generation, verified flag and editable notes), search, filter and CSV export |
| **ES / EN** (top right) | interface language |

#### Features

* **Configure first, power-cycle later.** Fill in the form, press *Write*, and the app waits for you to switch the buoy
  off and on. It then connects, reads, writes and verifies inside the ~90 s window in which the buoy accepts commands,
  so you no longer race against the clock.
* **Automatic detection** of the serial adapter, of the firmware generation (`0x28` / `0x59`) and of a password, with
  error messages that say what to check (busy port, adapter unplugged, buoy asleep, wrong password, ...).
* **Only what you change is written.** The current configuration is read first and just the modified fields are
  applied on top of it, so unknown bits and battery readings are never clobbered.
* **Registry of configured buoys**: every write is logged (before/after values, firmware generation, verification
  result, free-text note) in `%AppData%\rs109m\registry.json`, grouped per MMSI, searchable and exportable to CSV.
* **Batch mode**: after a successful write, *Next buoy* keeps the same settings and bumps the number in the name
  (`AFRICA-01` → `AFRICA-02`).
* Spanish and English interface.

Build (Windows needs the WebView2 runtime, included in Windows 11):

```
# requirements: Go >= 1.25, Node.js, and the Wails 3 CLI (go install github.com/wailsapp/wails/v3/cmd/wails3@latest)
cd app
wails3 build          # -> app/bin/rs109m-app.exe
go test ./internal/...
```

Command line tool in Go (no Python needed), it waits until you power-cycle the buoy:

```
go build -o rs109cli.exe ./cmd/rs109cli
rs109cli -port COM3 read
rs109cli -port COM3 write -name AFRICA-01
```

## About the buoy

The device is sold by [Socotran](http://web.archive.org/web/20210806132018/https://socotran.com/products/fishing-net-tracker-locator-gps-marine-ais-netsonde-net-sonde-for-boating-rs-109m) and is also available on Ali\*xpress and e\*ay. In the UK, it is also sold by [East Anglian Radio](http://web.archive.org/web/20210806152420/https://www.eastanglianradio.com/rs-109-ais.html).

[![buoy complete](images/buoy_800px.jpg)](images/buoy.jpg)

Information was gathered by personal observations like photographs of the PCB, and logging of the data stream while configuring.

## Attention

It is questionable if this device could be operated as a proper ("valid", "legal") AIS device!

Take appropriate measures when trying out things (e.g. shield RF, dummy load).

See [FCC statement](http://web.archive.org/web/20210806152632/https://docs.fcc.gov/public/attachments/DA-18-1211A1_Rcd.pdf) concerning the ban of fishing net buoys that use radio frequencies reserved for marine navigation safety.

## rs109m.py

[rs109m.py](rs109m.py) is a configuration tool written in Python 3.


```
usage: rs109m.py [-h] [-d DEVICE] [-m MMSI] [-n NAME] [-i INTERVAL] [-t TYPE]
                 [-c CALLSIGN] [-v VENDORID] [-u UNITMODEL] [-s SERNUM]
                 [-A REFA] [-B REFB] [-C REFC] [-D REFD] [-P PASSWORD]
                 [--setpass SETPASS] [--clearpass] [-E] [-W] [-R]

RS-109M Net Locator AIS buoy configurator

options:
  -h, --help            show this help message and exit
  -d, --device DEVICE   serial port device (e.g. /dev/ttyUSB0)
  -m, --mmsi MMSI       MMSI
  -n, --name NAME       ship name
  -i, --interval INTERVAL
                        transmit interval in s [30..600]
  -t, --type TYPE       ship type, eg sail=36, pleasure craft=37
  -c, --callsign CALLSIGN
                        call sign
  -v, --vendorid VENDORID
                        AIS unit vendor id (3 characters)
  -u, --unitmodel UNITMODEL
                        AIS unit vendor model code
  -s, --sernum SERNUM   AIS unit serial num (some buoys report battery level %
                        here)
  -A, --refa REFA       Reference A (distance AIS to bow (m); some buoys
                        report battery voltage here)
  -B, --refb REFB       Reference B (distance AIS to stern (m)
  -C, --refc REFC       Reference C (distance AIS to port (m)
  -D, --refd REFD       Reference D (distance AIS to starboard (m)
  -P, --password PASSWORD
                        password to access Net Locator
  --setpass SETPASS     set new password (use -P for current password, default
                        000000)
  --clearpass           clear password (use -P for current password, default
                        000000)
  -E, --extended        operate on 0xff size config instead of default 0x40
  -W, --write           write config to Net Locator
  -R, --noread          do not read from Net Locator
```

## Internals

Unscrewing the cap gives access to on/off switch (a magnet which acts on a reed relais) and the charging and programming connectors:

[![buoy connectors](images/buoy_connectors_800px.jpg)](images/buoy_connectors.jpg)

The PCB in all its glory:

[![pcb complete](images/pcb_complete_800px.jpg)](images/pcb_complete.jpg)

[![pcb front side](images/pcb_front_800px.jpg)](images/pcb_front.jpg)

[![pcb back side](images/pcb_back_800px.jpg)](images/pcb_back.jpg)


## Manufacturer's software

The software is available upon request from the dealer.
There are two variants (ST_109M_SETTING.exe and RS_10xM_SETTING.exe) which are functionally identical — the RS-10xM version is a rebrand with a different icon and default device name.

It is a Qt application compiled for Windows. I could get it to start with Wine 6.14 on Linux (Linux 5.12.15-arch1-1 x86_64, ArchLinux distribution), but had no chance to get the serial communications running.

![programming software screenshot](images/pcsw17_screenshot_en.png)

Using the software on a Windows VM, I was able to produce some [logs](logs/) to get knowledge of the serial protocol.

"Production mode" seems to do nothing more than incrementing MMSI number on subsequent writes.

## Configuration protocol

See [logs dir](logs/) for data I obtained while doing tiny configuration changes.

The protocol is via serial 115200,8n1.

Device expects an init sequence with a password. This password is a weak protection, as it defaults to 000000 and is in the range of 0..999999.
It seems that the password protection can be bypassed by supplying a zero-length password init sequence.

Initialisation has to take place in the first few seconds after power-up.

After init, you can do 3 things:
 * read config
 * write config
 * set/clear password

Config is done as a whole block of data with some values weirdly stuffed together to save some space.

Original software always reads/writes 0x40 bytes, but there is possibility to access 0xff bytes.

When supplying an "update" command without actually delivering any data, there seems to be a glitch leading to contents from an unknown memory region being stored in config space.
This can be restored by simply copying default memory contents (0xff length) again.

Different buoy variants encode battery status differently:
 * Some buoys send battery voltage as 1/10V in place of the Reference A value.
 * Some buoys report battery level (%) in the vendor serial number field.

Battery voltage is measured via a voltage divider (43k/56k or 47k/56k - can not measure exactly due to small part size) on PB1 (pin 19) of the STM32F103.

### Older and newer firmware: command header byte

Newer units are configured with the "RS-109MN" software (V1.03, 2025). They do not accept the original init
sequence: the buoy answers the ASCII string `ER` (`45 52`) instead of `95 20`, and never accepts a configuration.

The only difference found is the first byte of the init and password commands, which is `0x28` on the newer
firmware instead of `0x59`. Everything else (default password `000000`, reply codes, read/write commands,
config layout) is unchanged:

| command                    | older firmware                  | newer firmware                  | reply       |
|----------------------------|---------------------------------|---------------------------------|-------------|
| init / login               | `59 01 42 06 <password>`        | `28 01 42 06 <password>`        | `95 20`     |
| clear password             | `59 02 42 06 <password>`        | `28 02 42 06 <password>` (*)    | `95 20`     |
| set password               | `59 03 42 06 <old><new>`        | `28 03 42 06 <old><new>` (*)    | `95 20`     |
| read config                | `51 40`                         | `51 40`                         | `25 40 <64 bytes>` |
| write config               | `55 40 <64 bytes>`              | `55 40 <64 bytes>`              | `75 40`     |

`<password>` is 6 ASCII digits. A zero-length init (`<hdr> 01 42 00`) was accepted by the newer firmware, too.
(*) taken from the strings of the manufacturer's software, not tested on a device.

`rs109m.py` tries the `0x28` header first and falls back to `0x59`, so it works with both firmware variants.
It prints which header was accepted (`Command header: 0x28`).

After power-up the buoy only accepts the init sequence for roughly the first 90 seconds. Later it goes to power
save and does not answer at all. If you get `Could not initialize with password.` switch the buoy off and on and
run the tool again right away.

## Hardware

Buoy is built around Si4463 radio.

Microprocessor matches the layout of ubiquitous STM32F103C8, but as it has no markings, it could as well be a clone or different STM32 ARM µC.
A SWDIO debug port is available on the PCB (marked G=ground, C=clock, D=swdio, V=VCC), but did not check.

GPS module is ATGM332D with GPS and BDS/BeiDou support, but no GLONASS. It seems to be tied only with its TX pin to an RX pin of the µC.

[Adrain Studer did also some investigations](https://mobile.twitter.com/AdiStuder/status/1380290819056304130) and posted a [pcb photo](http://web.archive.org/web/20210809180746/https://pbs.twimg.com/media/Ex3FZafUcAIMJLL?format=jpg&name=4096x4096).

See [MAIANA AIS project](https://github.com/peterantypas/maiana) for a far more capable Open Source board.

## License

The code and documentation added in this fork (the desktop app and the Go command line tool under [`app/`](app/), the
support for the newer firmware in `rs109m.py` and the README additions) are released under the [MIT License](LICENSE).

This fork is based on [speters/rs109m](https://github.com/speters/rs109m), which does not declare a license. The
material that comes from it (the original `rs109m.py` code, `logs/`, `images/`, `datasheets/` and the original
documentation) is not covered by the MIT License above and stays under its author's rights. If you want to reuse
those parts, ask the original author.
