---
seo_title: "3270Web — IBM 3270 terminal emulation in a browser tab"
description: >-
  Open a tab, connect to any TN3270 host and work exactly like you would at
  a real 3270 terminal — with AI Chat, chaos exploration and session
  recording.
hide:
  - toc
---

<div class="hero" markdown>
<div class="split" markdown>
<div markdown>

<div class="hero-lockup">
<p class="hero-mark"></p>
</div>

# The mainframe, in a browser tab

<p class="lede" markdown>
3270Web is a terminal for IBM mainframe applications that runs in a browser tab, so there is nothing to install on the desk. Record a screen flow once, then replay it instead of repeating the same keystrokes. Self-hosted and open source; the terminal and recording need no AI account.
</p>

<div class="hero-actions" markdown>
[Run the sample in three steps](quick-start.md){ .md-button .md-button--primary }
[Install for keeps](installation.md){ .md-button }

</div>

</div>
<div markdown>

<div class="term" role="img" aria-label="The quick start: one docker run command, then open localhost:3270 and choose Try the sample terminal">
  <div class="term-head">
    <span>quick start</span>
    <span class="right">localhost:3270</span>
  </div>
  <pre class="term-body"><span class="sig">$</span> docker run --rm -p 127.0.0.1:3270:3270 \
    ghcr.io/3270io/3270web:latest
<span class="cmt"># open http://localhost:3270</span>
<span class="cmt"># choose Try the sample terminal</span>
<span class="cmt"># then Start recording</span></pre>
</div>

</div>
</div>

<p class="hero-facts">Runs as one binary, a Docker image or a Compose stack. Any modern browser is the client. Recordings are JSON that 3270Connect replays.</p>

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

## Who it is for

<div class="grid cards two" markdown>

-   :material-monitor: **Operate a mainframe from a browser**

    A full TN3270 terminal, the network protocol IBM mainframes speak, in any
    modern browser. PF keys, an on-screen keypad, the IBM 3270 font, and a
    command palette on ++ctrl+k++. Nothing to install, package or patch on
    each desk.

    [:octicons-arrow-right-24: Connect and use 3270Web](configuration.md) ·
    [Keyboard and controls](keyboard-and-controls.md)

-   :material-clipboard-check-outline: **Answer a business question**

    For people who know what they need but not the green-screen route to it.
    A guided task asks for its inputs and returns its outputs while the screens
    it works stay in view. AI chat can drive a session too, with your approval,
    on the AI provider you choose.

    [:octicons-arrow-right-24: Guided business tasks](business-tasks.md) ·
    [AI chat mode](ai-chat.md)

-   :material-record-circle: **Record and automate**

    Record a flow once and keep it as a workflow JSON file: replay it here,
    over the REST API, or at scale with 3270Connect. Chaos exploration walks an
    application and maps every screen and transition. An MCP server lets an AI
    assistant drive a session.

    [:octicons-arrow-right-24: Recordings and playback](workflow.md) ·
    [REST API](rest-api.md) · [MCP server](mcp.md)

-   :material-account-group: **Run it for a team**

    One self-hosted instance instead of a per-desk rollout: local accounts or
    your identity provider, hosts assigned per person, each person's work kept
    apart, rate limits and an always-on audit trail.

    [:octicons-arrow-right-24: User accounts and sign-in](authentication.md) ·
    [Running a shared instance](multi-user.md)

</div>

## What it looks like

<figure markdown>
  ![A live 3270 session in the browser](images/yorkshire_image.png)
  <figcaption>A live session in the default Yorkshire Mainframe Terminal theme.</figcaption>
</figure>
