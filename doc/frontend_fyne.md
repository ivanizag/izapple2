# The Fyne frontend

`a2fyne` is a desktop application made with [Fyne](https://fyne.io/). Around the
screen of the machine it has menus, a toolbar, a status bar and a side panel,
and everything the emulator can do is there: the machine can be chosen,
configured, turned off and on and changed without going back to the command line.

## Building

Fyne needs a C compiler and the graphics developer files of the platform. See
[the Fyne prerequisites](https://docs.fyne.io/started/) for the list of
packages of your distribution. On Linux the sound needs the ALSA developer files
as well, `libasound2-dev` on Debian and Ubuntu.

``` terminal
git clone https://github.com/ivanizag/izapple2
cd izapple2/frontend/a2fyne
go build .
```

## Running

``` terminal
casa@servidor:~$ ./a2fyne
```

The [command line options](command_line.md) are the same as everywhere else.
They are not needed, as almost all of them can be changed on the window.

## The window

The toolbar has power, pause, reset and full speed; boot a disk, choose a
machine and configure it; next monitor, save the screen and force capitals; mute
and volume; and on the right the debugger, the console, the full screen and the
side panel.

The status bar has the messages, the drives that are spinning, the video mode
and the real speed.

The side panel has four tabs:

- **Media**: the diskette drives, with the track the head is on and buttons to
  insert and eject, the hard disks and the tape player.
- **Cards**: the slots with what each card reports about itself, and a button to
  change it.
- **Machine**: the board, the ROMs, the memory, the clock and the speed.
- **Input**: the gamepads, the paddles, the buttons and the mouse as the machine
  reads them.

## Disks and tapes

A diskette can be inserted while the machine runs. Hard disks and 3.5" disks go
on a SmartPort card and need to restart the machine. *File* has both ways, the
disks built in the emulator, the recent ones and the option to open an URL.

Files can be dropped on the window:

- A disk dropped on a drive of the side panel goes to that drive.
- Anywhere else, there is a question: which drive, or restart with it.
- With several files, there is a question to restart with all of them.
- A WAV file can go to the tape player or be used to restart.
- A `.cfg` file starts that machine.

## Machines

*Machine, Choose a machine* has the preconfigured models. *Configure* changes
everything of the current one: board, processor, ROMs, memory, the card in each
slot with its parameters, where to save the changes to the disks, and the
tracers. The result can be saved as a `.cfg` file, that the other frontends load
as well.

Changing the board also changes the ROMs, the processor and the memory to the ones
made for it. If the machine can't start with the new settings, the previous one
goes on and the dialog is shown again to correct them. *Turn off* cancels a machine
that takes too long to load.

The changes need to restart the machine. The speed, the diskettes, the tape, the
monitor, the capitals and the tracers can be changed at any moment.

## Tools

- **Debugger**: registers, flags, stack, program, memory and soft switches. Runs
  step by step, over a subroutine or until a cycle.
- **Console**: what the emulator prints, with a filter. The tracers write here.
- **Video pages**: the actual screen, the text and the two pages.
- **Characters of the ROM**.
- **Printer output**, of the Parallel Printer Interface card.

## Keys

| Key | What it does |
| --- | --- |
| F1 | Help |
| Ctrl-F2 | Reset |
| F4 | Trace the processor on the console |
| F5 | Full speed and back |
| F6 | Next monitor |
| F7 | Video pages |
| F8 | Side panel |
| F9 | Debugger |
| F10 | Next character set |
| Ctrl-F10 | Characters of the ROM |
| F11 | Full screen |
| F12 | Save the screen |
| Pause | Pause and resume |
| Ctrl-Shift-C, Ctrl-Insert | Copy the text of the screen |
| Ctrl-Shift-V, Shift-Insert | Paste as keystrokes |
| Ctrl-Shift-O | Boot a disk |
| Ctrl-Shift-N | Choose a machine |
| Ctrl-Shift-E | Configure the machine |
| Ctrl-Shift-R | Turn the machine off and on |
| Ctrl-Shift-S | Save the screen as... |
| Ctrl-Shift-Q | Quit |

Everything else goes to the machine, including Tab, Escape and the letters with
Ctrl. The left Alt is the Open-Apple key and the right Alt the Closed-Apple. On
the Base64A, F3 is the Delete key of that keyboard.

The menus do not open with Alt, as other applications do, because it is the
Open-Apple key.

## Joystick and mouse

The gamepads are used when there is one. If not, the mouse over the screen is
the joystick, unless the machine has a mouse card. *Machine, Joystick* changes
it.

## Preferences

*File, Preferences* has the light and dark appearance, where F12 saves the
screen and whether to start with the last machine used. They are kept, with the
recent disks, the volume and the options of the view, on the configuration
folder of Fyne.
