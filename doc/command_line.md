# Command Line Configuration Guide

This guide explains how to configure the izapple2 emulator using command line options.

## Table of Contents

- [Basic Usage](#basic-usage)
- [Models](#models)
- [Slot Configuration](#slot-configuration)
- [Keeping the Disk Images Unmodified](#keeping-the-disk-images-unmodified)
- [Reproducible Runs](#reproducible-runs)
- [Simplified Filename Configuration](#simplified-filename-configuration)
- [Reference](#reference)
- [Examples](#examples)
- [Tips](#tips)

## Basic Usage

```bash
izapple2 [options] [files...]
```

The emulator can be started with various command line options to customize the hardware configuration, and optionally with disk image files to load.

## Models

Models are pre-configured hardware setups that define the Apple II variant to emulate. Each model specifies the board type, CPU, ROM, default cards, and other hardware characteristics. It also loads a default set of diskettes.

### Available Models

Use the `-model` flag to select a model:

```bash
izapple2 -model=2enh
```

**Available models:**

- `2` - Apple ][
- `2c` - Apple IIc, with ROM 4 and a 1Mb memory expansion card
- `2c_rom0` - Apple IIc, with ROM 0, the one with UniDisk 3.5 support
- `2c_rom255` - Apple IIc, with the original ROM 255
- `2c_rom3` - Apple IIc, with ROM 3 and a 1Mb memory expansion card
- `2e` - Apple IIe
- `2enh` - Apple //e (default, enhanced version)
- `2plus` - Apple ][+
- `base64a` - Base 64A
- `basis108` - Basis 108
- `cpm` - Apple ][+ with CP/M
- `cpm288` - Apple ][e with CP/M on a Softcard II
- `cpm3` - Apple //e with CP/M 3.0
- `cpm65` - Apple //e with CPM-65
- `cpmapplicard` - Apple ][e with CP/M on a PCPI Applicard
- `desktop` - Apple II DeskTop
- `dos32` - Apple ][ with 13 sectors disk adapter and DOS 3.2x
- `forth` - Apple ][+ with FORTH in ROM
- `pascal` - Apple //e with Apple Pascal 1.3
- `prodos` - Apple //e ProDOS
- `swyft` - Swyft
- `ultraterm` - Apple ][+ with Videx Ultraterm demo

The model `none` starts from the settings shared by all the models, with no board, ROM or character generator ROM. They have to be given with `-board`, `-rom` and `-charrom`:

```bash
izapple2 -model=none -board=2plus -rom=myrom.rom -charrom=mycharrom.rom
```

For a complete list of available models, see the `configs/` directory or run:

```bash
izapple2 -h
```

### Custom Models

You can create custom model configuration files (`.cfg` format) and load them by specifying the filename:

```bash
izapple2 -model=myconfig.cfg
```

The `parent` of a configuration can be a model or another `.cfg` file, looked for
in the current directory and next to the file that names it.

Set the `IZAPPLE2_CUSTOM_MODEL` environment variable to specify a default location for custom model files.

## Slot Configuration

The Apple II has 8 expansion slots (0-7) where peripheral cards can be installed. Each slot can be configured independently.

### Full Slot Configuration Syntax

The full syntax for configuring a slot is:

```bash
-s<slot> <card_name>[,<param1>=<value1>,<param2>=<value2>,...]
```

**Example:**
```bash
izapple2 -s6 diskii,disk1="mydisk.dsk",disk2="backup.dsk"
```

### Available Cards

Common cards include:

- `diskii` - Disk II floppy drive controller
- `smartport` - SmartPort hard disk controller
- `liron` - UniDisk 3.5 interface card, a SmartPort with the original firmware
- `mouse` - Mouse card
- `parallel` - Parallel printer card
- `ssc` - Super Serial Card
- `vidhd` - VidHD graphics card
- `fastchip` - Accelerator card
- `language` - Language card (16KB RAM expansion)
- `empty` - No card installed

For a complete list of available cards and their parameters, see the individual card documentation files in the `doc/` directory or run:

```bash
izapple2 -h
```

### Slot Defaults

The default model (`2enh`) configures slots as follows:

- **Slot 0:** Language card
- **Slot 1:** ThunderClock Plus
- **Slot 2:** VidHD
- **Slot 3:** FastChip
- **Slot 4:** Mockingboard
- **Slot 5:** Empty
- **Slot 6:** Disk II with DOS 3.3
- **Slot 7:** Empty

The Apple IIe and the Apple IIc have the language card built in, on their
boards. With the boards `2e` and `2c`, slot 0 must be `language`.

The Apple IIc has no slots, what it has built in is on the slots its firmware
uses:

- Slot 0: the language card, `language`.
- Slots 1 and 2: the serial ports, `iicserial`, see [serial.md](serial.md).
- Slot 4: the memory expansion card, `iicmemory,size=1024`, for the ROMs 3 and
  4. Sizes of 256, 512, 768 or 1024 Kb. The ROMs 3 and 4 need it, without it
  they hang when ProDOS starts, the empty bus is not emulated.
- Slot 6: the disk port, `iicdisk`. `disk1` is the internal 5.25 drive and
  `disk2` the external one. From ROM 0, `image1` to `image4` are SmartPort
  devices on the external port, UniDisk 3.5 drives or hard disks, booted with
  `PR#5`. `sequencer` emulates the 5.25 drives as `diskiiseq`.

```bash
# A IIc with a hard disk on the SmartPort
izapple2 -model 2c -s6 iicdisk,disk1=dos33.dsk,image1=harddisk.po
```

The disks named in the command line go to the disk port: the diskettes to the
5.25 drives, and the block devices to the SmartPort.

The 80/40 switch of the IIc is down, on 40 columns, unless the machine starts
with `-iic80ColumnSwitch`. The programs read it, usually when they start, to
choose between 40 and 80 columns, the firmware does not use it. The windowed
frontends move it with Ctrl-F3, the libretro core with its options and the
headless frontend with `iic80columnswitch`.

```bash
# A IIc for the programs that start on 80 columns
izapple2 -model 2c -iic80ColumnSwitch
```

## Keeping the Disk Images Unmodified

When the software saves, the emulator writes to the disk it was given, in the file
it was loaded from. With `-saveDir` the changes go to an overlay file in that
directory instead, and the image is only ever read:

```bash
izapple2 -saveDir ~/.izapple2/saves mygame.dsk
```

The directory is created if it does not exist.

The overlay is named after the disk with `.ovl` added, and holds only the parts
the software wrote, so it is small: a few kilobytes for a diskette, and for a
32Mb hard disk only the blocks that were saved. Loading the same disk again puts
them back on top of the image.

Because the image is only read, this also makes writable the disks that could
not be written at all: the ones inside a zip or a gzip, the ones loaded from an
URL, and the ones embedded in the executable.

An overlay carries a checksum of the image it was made from and is refused if it
does not match, so it is never applied to a different disk that happens to have
the same name.

The cards that write to their disks, `diskii`, `diskiiseq`, `smartport`,
`prodosblock`, `liron` and the `iicdisk` port of the Apple IIc, take a `savedir`
parameter of their own. It defaults to the `-saveDir` of the machine, and `none`
writes back to the image even when the machine has one:

```bash
# The hard disk keeps its saves apart, the diskette is written in place
izapple2 -saveDir ~/saves -s7 smartport,image1=big.hdv -s6 diskii,disk1=work.dsk,savedir=none
```

WOZ diskettes are written as well, on the tracks the image has. A WOZ image with
its write protect tab on is write protected for the software, unless there is a
save directory: the image is not modified then. Both `diskii` and `diskiiseq`
save their WOZ diskettes.

NIB diskettes are read only by nature and never write, with or without a save
directory.

## Reproducible Runs

By default the machine takes the time of the host: the clocks, the No-Slot
Clock, the ThunderClock Plus and the FujiNet clock, give the date and time of
the host, and the cursor and the flashing characters blink with the host clock,
so they look right when the emulation runs faster than the real machine. The
random bits a drive reads where a WOZ diskette has no flux change on every run
too.

With `-startTime` the machine runs on a time of its own, that starts at the given
date and time and advances with the cycles run at the nominal clock, however fast
the emulation goes:

```bash
izapple2 -startTime 1985-03-15T10:30:00 -speed full mygame.woz
```

- The clocks give that time.
- The cursor and the flashing characters blink with the frames of the emulated
  machine, so they blink faster when the emulation runs faster.
- The random bits of the WOZ diskettes come from a source seeded with the start
  time.

The same steps on the same start time make the same results on every run. A
different start time gives different random bits.

The start time can be `2006-01-02T15:04:05`, `2006-01-02T15:04` or
`2006-01-02`, taken as UTC, or a time in RFC 3339 with its zone, like
`1985-03-15T10:30:00+01:00`.

## Serial Ports

The Super Serial Card, `ssc`, and the two serial ports of the Apple IIc,
`iicserial` on `-s1` and `-s2`, are connected to a device of the host with the
`device` parameter: `none`, `console`, `file`, `tcp` or `netmodem`, a modem that
dials to the internet with `ATDT host:port`:

```bash
# A Super Serial Card on slot 2, to connect with "nc -c localhost 1978"
izapple2 -s2 ssc,device=tcp

# The printer port of the IIc to a file
izapple2 -model 2c -s1 iicserial,device=file,file=printer.txt
```

See [serial.md](serial.md) for the devices, the switches of the card, the
commands of the firmware and how to try it.

A diskette with nowhere to save the changes is not write protected. The software can
write on it, but the changes are only in memory and are lost when the diskette is
ejected. The emulator warns about it on the console. They are the NIB ones and,
without a save directory, the files without write permission, the compressed ones,
the URLs and the embedded ones.

A disk that can be written can't be in two drives at the same time, as each drive
would overwrite what the other saves.

## Simplified Filename Configuration

### Positional Filename Arguments

The simplest way to load disk images is to pass them as positional arguments (without specifying a slot):

```bash
izapple2 disk1.dsk disk2.dsk
```

The emulator will automatically configure slots based on file types:
- **Diskettes:** Configured in slots 6 and 5 (up to 4 diskettes total)
- **Block devices:** Configured in slots 7 and 5 (up to 8 devices total)
- **WAV files:** Connected to the cassette tape input (one tape maximum)

#### How It Works

The emulator automatically:
1. Detects whether each file is a diskette (`.dsk`, `.do`, `.po` in diskette format), a tape recording (`.wav`) or block device
2. Creates the appropriate card configuration:
   - **Diskettes** → `diskii` card in slot 6 (first two) and slot 5 (next two)
   - **Block devices** → `smartport` card in slot 7 (first) and slot 5 (remaining). With three or
     four diskettes the slot 5 is taken, and up to two block devices go in slot 7
   - **WAV files** → cassette tape input, as with the `-tape` flag

If a tape is the only file provided, no disk card is configured so that the machine goes directly to the BASIC prompt, ready to `LOAD` from the tape.

Another tape can be put in the recorder while the machine runs, replacing the
one there was: drop the WAV file on the window of a2sdl, a2sdl3 or a2ebiten,
or use the `tape` command of the headless frontend. Programs using izapple2 as
a library call `LoadTape`.

#### Examples

```bash
# Single diskette → slot 6
izapple2 mydisk.dsk

# Two diskettes → slot 6 (both disks)
izapple2 disk1.dsk disk2.dsk

# Three diskettes → slot 6 (first two), slot 5 (third)
izapple2 disk1.dsk disk2.dsk disk3.dsk

# Four diskettes → slot 6 (first two), slot 5 (last two)
izapple2 disk1.dsk disk2.dsk disk3.dsk disk4.dsk

# Tape recording → cassette input, no disk card, type LOAD to read it
izapple2 game.wav
```

### Partial Slot Configuration

If the default slot assignment doesn't meet your needs, you can configure specific slots using just filenames. The emulator will automatically detect the file type and create the appropriate card configuration.

#### Syntax

Instead of the full configuration:
```bash
izapple2 -s4 diskii,disk1="disk.dsk"
```

You can simply use:
```bash
izapple2 -s4 disk.dsk
```

#### Multiple Files in One Slot

You can specify multiple files separated by commas:

```bash
# Two diskettes in slot 6
izapple2 -s6 disk1.dsk,disk2.dsk

# Equivalent to:
izapple2 -s6 diskii,disk1="disk1.dsk",disk2="disk2.dsk"
```

**Limitations:**
- Disk II cards support a maximum of 2 diskettes per slot
- You cannot mix diskettes and block devices in the same slot

### Disk Aliases

The emulator provides convenient aliases for common disk images:

- `dos33` → `<internal>/dos33.dsk`
- `prodos` → `<internal>/ProDOS_2_4_3.po`
- `cpm` → `<internal>/cpm_2.20B_56K.po`
- `cardcat` → `<internal>/Card Cat 1.7.dsk`

**Example:**
```bash
izapple2 -s6 dos33
# Equivalent to: izapple2 -s6 diskii,disk1="<internal>/dos33.dsk"
```

They can also be the value of the disks of a card: `-s6 diskii,disk1=dos33`.

## Reference

Complete command line options reference:

<!-- doc/usage.txt start -->
```terminal
Usage:  izapple2 [file]
  file
    	path to image to use on the boot device
  -board string
    	main board, can be '2plus', '2e', '2c', 'base64a' or 'basis108' (default "2e")
  -charrom string
    	rom file for the character generator (default "<internal>/Apple IIe Video Enhanced.bin")
  -cpu string
    	cpu type, can be '6502' or '65c02' (default "65c02")
  -forceCaps
    	force all letters to be uppercased (no need for caps lock!)
  -iic80ColumnSwitch
    	start with the 80/40 switch of the Apple IIc up, on 80 columns
  -model string
    	set base model, 'none' to give the board, rom and charrom as parameters (default "2enh")
  -mods string
    	comma separated list of mods applied to the board, the one available is 'four-colors'
  -nsc string
    	add a DS1216 No-Slot-Clock on the main ROM (use 'main') or a slot ROM (default "none")
  -profile
    	generate profile trace to analyse with pprof
  -ramworks string
    	memory to use with RAMWorks card, max is 16384 (default "8192")
  -rgb
    	emulate the RGB modes of the 80col RGB card for DHGR
  -rom string
    	main rom file (default "<internal>/Apple2e_Enhanced.rom")
  -romx
    	emulate a RomX
  -s0 string
    	slot 0 configuration. (default "language")
  -s1 string
    	slot 1 configuration. (default "thunderclock")
  -s2 string
    	slot 2 configuration. (default "vidhd")
  -s3 string
    	slot 3 configuration. (default "fastchip")
  -s4 string
    	slot 4 configuration. (default "mockingboard")
  -s5 string
    	slot 5 configuration. (default "empty")
  -s6 string
    	slot 6 configuration. (default "diskii,disk1=<internal>/dos33.dsk")
  -s7 string
    	slot 7 configuration. (default "empty")
  -saveDir string
    	directory to keep what the software writes to the disks, leaving the images unmodified. 'none' to write back to the images (default "none")
  -screen string
    	monitor the screen is shown on, can be 'color', 'colorscanlines', 'green' or 'greenscanlines' (default "colorscanlines")
  -showConfig
    	show the calculated configuration and exit
  -speed string
    	cpu speed in Mhz, can be 'ntsc', 'pal', 'full' or a decimal nunmber (default "ntsc")
  -startTime string
    	date and time the machine starts at, like 1985-03-15T10:30:00, to run on the time of the machine instead of the host's and get the same results on every run. 'none' to use the time of the host (default "none")
  -tape string
    	WAV file with a tape recording for the cassette input (default "none")
  -trace string
    	trace CPU execution with one or more comma separated tracers (default "none")

The available pre-configured models are:
  2: Apple ][
  2c: Apple IIc
  2c_rom0: Apple IIc, ROM 0 with UniDisk 3.5 support
  2c_rom255: Apple IIc, ROM 255
  2c_rom3: Apple IIc, ROM 3 with memory expansion
  2e: Apple IIe
  2enh: Apple //e
  2plus: Apple ][+
  base64a: Base 64A
  basis108: Basis 108
  cpm: Apple ][+ with CP/M
  cpm288: Apple ][e with CP/M on a Softcard II
  cpm3: Apple //e with CP/M 3.0
  cpm65: Apple //e with CPM-65
  cpmapplicard: Apple ][e with CP/M on a PCPI Applicard
  desktop: Apple II DeskTop
  dos32: Apple ][ with 13 sectors disk adapter and DOS 3.2x
  forth: Apple ][+ with FORTH in ROM
  gaming: Apple //e for gaming
  pascal: Apple //e with Apple Pascal 1.3
  prodos: Apple //e Prodos
  swyft: swyft
  ultraterm: Apple ][+ with Videx Ultraterm demo
Custom models may be specified by filename.  Use 'IZAPPLE2_CUSTOM_MODEL' to set default location.

The available cards are:
  applicard: PCPI Applicard Z80 card to run CP/M
  brainboard: Firmware card. It has two ROM banks
  brainboard2: Firmware card. It has up to four ROM banks
  dan2sd: Apple II Peripheral Card that Interfaces to a ATMEGA328P for SD card storage
  diskii: Disk II interface card
  diskiiseq: Disk II interface card emulating the Woz state machine
  fastchip: Accelerator card for Apple IIe (limited support)
  forthrom: Firmware card with Forth. It replaces the Basic ROM
  fujinet: SmartPort interface card hosting the Fujinet
  language: Language card with 16 extra KB for the Apple ][ and ][+
  liron: Apple UniDisk 3.5 interface card, Liron, a SmartPort on an IWM
  memexp: Memory expansion card
  mockingboard: Mockingboard sound card with two AY-3-8913 sound generators
  mouse: Mouse card implementation, does not emulate a real card, only the firmware behaviour
  multirom: Multiple Image ROM card
  parallel: Card to dump to a file what would be printed to a parallel printer
  prodosblock: ProDOS block device interface card
  prodosromcard3: A bootable 4 MB ROM card by Ralle Palaveev
  prodosromdrive: A bootable 1 MB solid state disk by Terence Boldt
  saturn: RAM card with 128Kb, it's like 8 language cards
  smartport: SmartPort interface card
  softswitchlogger: Card to log softswitch accesses
  ssc: Serial port with a 6551 ACIA connected to the console, a file, a TCP port or a modem to the internet
  swyftcard: Card with the ROM needed to run the Swyftcard word processing system
  thunderclock: Clock card
  videx: Videx Videoterm compatible 80 columns card
  videxultraterm: Videx Utraterm compatible 80 columns card
  vidhd: Firmware signature of the VidHD card to trick Total Replay to use the SHR mode
  z80softcard: Microsoft Z80 SoftCard to run CP/M
  z80softcard2: Microsoft Z80 SoftCard II to run CP/M

The available tracers are:
  cpm: Trace CPM BDOS calls skipping terminal IO
  cpm65: Trace CPM65 BDOS calls skipping terminal IO
  cpm65full: Trace CPM65 BDOS calls
  cpmfull: Trace CPM BDOS calls
  cpu: Trace CPU execution
  mli: Trace ProDOS MLI calls
  mos: Trace MOS calls with Applecorn skipping terminal IO
  mosfull: Trace MOS calls with Applecorn
  panicss: Panic on unimplemented softswitches
  rom: Trace monitor ROM calls
  ss: Trace softswitches calls
  ssreg: Trace softswitches registrations
  ucsd: Trace UCSD system calls

```
<!-- doc/usage.txt end -->


## Examples

### Basic Examples

```bash
# Start with default configuration
izapple2

# Start with a specific disk
izapple2 mydisk.dsk

# Use a different model
izapple2 -model=2plus

# Show current configuration
izapple2 -showConfig
```

### Slot Configuration Examples

```bash
# Configure slot 4 with a diskette (simplified)
izapple2 -s4 games.dsk

# Configure slot 4 with two diskettes (simplified)
izapple2 -s4 disk1.dsk,disk2.dsk

# Configure slot 7 with a hard disk (full syntax)
izapple2 -s7 smartport,image1="harddisk.po"

# More than two hard disks. ProDOS sees only the first two of a card in slot 7,
# the one that boots, and all of them in the other slots
izapple2 boot.dsk -s5 smartport,image1=a.hdv,image2=b.hdv,image3=c.hdv

# Configure multiple slots
izapple2 -s4 disk1.dsk -s5 disk2.dsk -s7 smartport,image1="hd.po"

# Mix simplified and full syntax
izapple2 -s4 mydisk.dsk -s6 diskii,disk1="boot.dsk",disk2="data.dsk"
```

### Advanced Examples

```bash
# Apple IIe with custom speed and tracing
izapple2 -model=2enh -speed=2.0 -trace=cpu,ss

# Maximum RAM configuration
izapple2 -ramworks=16384

# Custom ROM with RGB output
izapple2 -rom=custom.rom -rgb

# Multiple disks with different configurations
izapple2 -s6 dos33 -s5 disk1.dsk,disk2.dsk -s7 smartport,image1="hd.po"
```

### Positional Arguments Examples

```bash
# Boot from a specific disk
izapple2 mydisk.dsk

# Load multiple diskettes
izapple2 boot.dsk data1.dsk data2.dsk

# Combine positional arguments with slot configuration
izapple2 -s7 smartport,image1="harddisk.po" boot.dsk
```

## Tips

1. **Flags must come before positional arguments** in the command line
2. **Use quotes** around filenames with spaces: `-s6 "my disk.dsk"`
3. **Boolean flags** use `true`, `false` or nothing: `-showConfig=true` is the same as `-showConfig`
4. **View all options** with `izapple2 -h`
5. **Test configurations** with `-showConfig` to see the final setup without starting the emulator


