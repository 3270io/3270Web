---
seo_title: "3270Web — the enterprise 3270 terminal in a browser tab"
description: >-
  A full TN3270 terminal in any browser, with nothing to install. Work the
  host yourself, ask in plain English, or connect an assistant over MCP. Free
  and open source.
hide:
  - toc
  - navigation
---

<div class="hero" markdown>

<div class="hero-lockup">
<p class="hero-mark"></p>
</div>

# The enterprise 3270 terminal that runs in a browser tab

<p class="lede" markdown>
Work the host yourself, ask for what you need in plain English, or let your own assistant drive it over MCP. Nothing to install on the desk. Open source, self-hosted and free to use, for business or for yourself.
</p>

<div class="hero-actions" markdown>
[Run the sample in three steps](quick-start.md){ .md-button .md-button--primary }
[Install for keeps](installation.md){ .md-button }

</div>

</div>

<div class="home-stage">
<svg class="home-wires" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path class="w1" d="M28.9 37.9C54 37.9 54 58.1 76.4 58.1"/><path class="w2" d="M51.8 53C65 53 63 66.7 76.4 66.7"/></svg>
<div class="home-tn" aria-label="A 3270 customer account screen">
<pre><span class="t"> PETSTORE</span>                    <span class="w">CUSTOMER ACCOUNT</span>               <span class="b">2026-12-05</span>
<span></span>
 Customer . . . <span class="in"> C1042  </span>      Tier . . . <span class="y">GOLD</span>
 Name . . . . . <span class="w">Harbour Pets Ltd</span>
 Town . . . . . <span class="w">Whitby</span>            Since  . . <span class="w">2019-03-14</span>
<span></span>
 Balance  . . . <span class="y hit h1">    1,284.50</span>      Orders . . <span class="w">27</span>
 Overdue  . . . <span class="r">      312.00</span>      Invoices . <span class="w">3 open</span>
<span></span>
 <span class="hit h2"><span class="b">INV-20871</span>   2026-10-02      <span class="r">312.00   OVERDUE 34 DAYS</span></span>
 <span class="b">INV-21044</span>   2026-11-18      486.25   DUE 2026-12-18
 <span class="b">INV-21102</span>   2026-11-30      486.25   DUE 2026-12-30
<span></span>
 Command ===> <span class="cur"> </span>
<span></span>
 <span class="t">PF3 Back   PF5 Refresh   PF7 Up   PF8 Down   PF12 Cancel</span></pre>
<div class="home-oia"><span><b>4-A</b></span><span>MODEL <b>2</b></span><span>SIZE <b>24x80</b></span><span class="end">CURSOR <b>13,15</b></span></div>
</div>
<div class="home-agent">
<p class="home-agent-head">Agent, over MCP</p>
<p class="you s1">What does Harbour Pets owe us, and is anything overdue?</p>
<p class="tool s2"><i>key</i> Main menu, option 1</p>
<p class="tool s3"><i>fill</i> Customer = C1042, Enter</p>
<p class="tool s4"><i>read</i> Balance <em>row 7</em></p>
<p class="tool s5"><i>read</i> Overdue invoice <em>row 10</em></p>
<p class="ans s6">They owe <b>£1,284.50</b>. One invoice is overdue: <b>INV-20871</b>, £312.00, 34 days late.</p>
</div>
</div>
<p class="home-stage-note">Sample data from the bundled <a href="sample-apps/">pet store application</a>. The agent shows every key it presses and every field it reads, so keep your assistant's tool-approval prompt on and nothing changes on the host without your say-so.</p>

<div class="home-free" markdown>
<div markdown>
<b>0.00</b>

No licence fee and no per-seat charge. Free for business and personal use.
</div>
<div markdown>
<b>OPEN SOURCE</b>

AGPL-3.0 on GitHub: read it, audit it, change it. [Commercial terms](licence.md) exist if you need them.
</div>
<div markdown>
<b>YOUR SERVER</b>

Self-hosted, with the [AI provider you choose](ai-providers.md). Your host data stays where you put it.
</div>
</div>

## See it in action

Under a minute: connect, sign on, work the screens, the command palette, and
where the automation lives. Recorded from a live session against the bundled
sample application.

<figure class="demo-video">
  <video controls preload="none" playsinline poster="/videos/showcase-tour.jpg"
         aria-label="3270Web tour: connecting, signing on, working the screens and the command palette">
    <source src="/videos/showcase-tour.webm" type="video/webm">
    <a href="/videos/showcase-tour.webm">Download the video</a>.
  </video>
</figure>

Eight shorter walk-throughs are on [Demonstration videos](demo-videos.md).

## Start from what you want to do

<div class="home-paths" markdown>

- [**Use a terminal**](browser-terminal.md)
  Sessions, PF keys, an on-screen keypad, fonts, themes and printing, in any modern browser.
- [**Ask in plain English**](ai-chat.md)
  AI chat and [guided business tasks](business-tasks.md) work the screens for you, with approval per action.
- [**Connect an assistant over MCP**](mcp.md)
  Point an MCP-capable assistant at a live session you can watch.
- [**Map an application with AI**](chaos-mode.md)
  Explore every screen and transition, name the business functions, compare environments.
- [**Record a screen flow**](workflow.md)
  Click through once and keep a JSON script. [3270Connect](https://3270connect.3270.io) replays it as a volume test.
- [**Run it for a team**](multi-user.md)
  [Accounts or your identity provider](authentication.md), assigned hosts, rate limits and an audit trail.

</div>

## What it looks like

<figure markdown>
  ![A live 3270 session in the browser](images/yorkshire_image.png)
  <figcaption>A live session in the default Yorkshire Mainframe Terminal theme.</figcaption>
</figure>
