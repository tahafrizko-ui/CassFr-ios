# CassFr on phones and tablets (remote host build)

Phones and tablets can't run the CassFr program, so this build lets the plugin
(running in Rustudio or Studio) talk to the program on **another device**.

## What changed

Program (`config.ini`):

| key | default | meaning |
| --- | --- | --- |
| `host` | `127.0.0.1` | `127.0.0.1` = this device only (same as before). `0.0.0.0` = other devices on your network can connect. |
| `access_token` | empty | A password. **Required** whenever `host` is not `127.0.0.1`; the program refuses to start without one. |

Plugin (Settings tab): new **Host** and **Token** boxes. Defaults are `localhost` and
no token, so nothing changes for normal desktop use.

Security fix: the original program listened on every network interface with no
password, so anyone on the same Wi-Fi could send it jobs that run on your account.
It now listens on this device only unless you turn network mode on, and network
mode needs the token.

## Option A: iPhone, iPad, or any phone (a computer runs CassFr)

1. On the computer, open `config.ini` and set:
   ```
   host=0.0.0.0
   access_token=PUT-A-LONG-RANDOM-STRING-HERE
   ```
2. Start CassFr (`CassFr.exe`, or the Mac/Linux file). Paste your cookie when asked.
3. Find the computer's address on your network (for example `192.168.1.20`) and allow
   port `38073` through its firewall if asked.
4. On the phone, in the CassFr plugin Settings tab: type the address into **Host**
   and the same `access_token` into **Token** (press Enter after each).
5. Reupload as usual. Dashboard: `http://192.168.1.20:38073/ui?token=YOUR-TOKEN`
   (open it once per browser).

Only do this on a network you trust. Never forward the port to the internet. Your
cookie stays on the computer; the phone only sends asset ids.

## Option B: Android (CassFr runs in Termux on the same phone)

1. Install Termux (from F-Droid), then in Termux:
   ```
   pkg update && pkg install golang
   ```
2. Copy this folder onto the phone, `cd` into it, then:
   ```
   go build -o cassfr ./cmd/assetreuploader
   termux-wake-lock
   ./cassfr
   ```
3. Leave `host` at the default. In the plugin leave Host as `localhost`.

Build it in Termux rather than using the Linux ARM file here: Go programs built
elsewhere often can't resolve DNS on Android.

## Building the plugin

The plugin source is in `plugin/`. Build it with Rojo 7.4.4:

```
rojo build plugin --output CassFr1.4.0.rbxm
```

## Files

- `dist/` has the program for Windows, Mac (Apple Silicon and Intel), and Linux.
- `cmd/`, `internal/`, `plugin/` are the source (GPL-3.0, same as the original).

## Not verified

- The Go tests pass, including new ones for the token and bind rules.
- The plugin changes were NOT run or syntax-checked, and I haven't built the `.rbxm`.
- Nothing was run against real Roblox, Rustudio, Termux, or a phone.
