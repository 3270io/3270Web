---
seo_title: "3270Web demonstration videos — watch it work before you install"
description: >-
  Short screen recordings with step-by-step captions: a tour of the
  terminal, connecting to a host, and recording a workflow and playing
  it back against a live session.
---

# Demonstration Videos

Short screen recordings of 3270Web doing real work against the bundled
[Pet Store sample application](sample-apps.md), with captions baked in.
Every video is recorded from a live session — nothing is mocked.

## 3270Web in Under a Minute

A tour of the essentials: connect, sign on, work the screens, the command
palette, and where the automation lives.

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/showcase-tour.jpg"
         aria-label="3270Web tour: connecting, signing on, working the screens and the command palette">
    <source src="/videos/showcase-tour.webm" type="video/webm">
    <a href="/videos/showcase-tour.webm">Download the video</a>.
  </video>
</figure>

## How To: Connect to a Host

The first session, end to end — enter a host address, connect, read the
operator information area, sign on.

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/howto-connect.jpg"
         aria-label="How to connect to a host, including the bundled sample apps">
    <source src="/videos/howto-connect.webm" type="video/webm">
    <a href="/videos/howto-connect.webm">Download the video</a>.
  </video>
</figure>

## How To: Record and Replay a Workflow

Capture a flow once (sign on, jump to the stock catalogue, sign off), save
it as a JSON recording, load it back and watch 3270Web replay it against
the live host. The same recordings drive [guided business
tasks](business-tasks.md) and the [REST API](rest-api.md).

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/howto-workflow.jpg"
         aria-label="How to record a workflow and replay it">
    <source src="/videos/howto-workflow.webm" type="video/webm">
    <a href="/videos/howto-workflow.webm">Download the video</a>.
  </video>
</figure>

## How To: Explore an Application with Chaos

Start a chaos run, watch it drive the screens on its own — favouring keys
it has not tried yet — open the live map of what it has discovered, stop
it, and read the discovery report it leaves behind. See [Chaos
Mode](chaos-mode.md) for everything the run can do afterwards.

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/howto-chaos.jpg"
         aria-label="How to run a chaos exploration">
    <source src="/videos/howto-chaos.webm" type="video/webm">
    <a href="/videos/howto-chaos.webm">Download the video</a>.
  </video>
</figure>

## How To: Themes and Terminal Fonts

Settings → Theme: from the default green phosphor to amber and back, with
the bundled 3270 glyph fonts — details in [Terminal
Fonts](terminal-fonts.md).

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/howto-themes.jpg"
         aria-label="How to change themes and terminal fonts">
    <source src="/videos/howto-themes.webm" type="video/webm">
    <a href="/videos/howto-themes.webm">Download the video</a>.
  </video>
</figure>

## How To: Keyboard, PF Keys and the Virtual Keypad

Function keys mapping to PF keys, the on-screen keypad for touch screens,
and the command palette — the full reference is [Keyboard and
Controls](keyboard-and-controls.md).

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/howto-keyboard.jpg"
         aria-label="How to use the keyboard, PF keys and the virtual keypad">
    <source src="/videos/howto-keyboard.webm" type="video/webm">
    <a href="/videos/howto-keyboard.webm">Download the video</a>.
  </video>
</figure>

## How To: Run Several Hosts at Once

Each session is a tab: open a second host from the + tab, switch with a
click, and every session keeps its place — more in [The Session
Manager](session-manager.md).

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/howto-sessions.jpg"
         aria-label="How to run several host sessions at once">
    <source src="/videos/howto-sessions.webm" type="video/webm">
    <a href="/videos/howto-sessions.webm">Download the video</a>.
  </video>
</figure>

## How To: Turn a Flow into a Business Task

The full life of a [guided business task](business-tasks.md): record a
flow, let the wizard name its inputs, check the guard on each step, mark
the answer on the final screen, review what the server reads back, then run
it from a form — no terminal knowledge needed.

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/howto-business-tasks.jpg"
         aria-label="How to run a guided business task">
    <source src="/videos/howto-business-tasks.webm" type="video/webm">
    <a href="/videos/howto-business-tasks.webm">Download the video</a>.
  </video>
</figure>

## The Bundled Sample Apps

What ships in the box: the connect-page picker, the Pet Store retail
system, and Snake on a second tab — the full list is in [Bundled Sample
Applications](sample-apps.md).

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/howto-sample-apps.jpg"
         aria-label="A tour of the eight bundled sample hosts">
    <source src="/videos/howto-sample-apps.webm" type="video/webm">
    <a href="/videos/howto-sample-apps.webm">Download the video</a>.
  </video>
</figure>

---

The videos are generated with `scripts/record-demo-videos.mjs`, which
drives a local 3270Web with Playwright and injects the captions as page
overlays while recording. To refresh them after a UI change:

```bash
go run ./cmd/3270Web            # in one terminal
node scripts/record-demo-videos.mjs   # in another
```
