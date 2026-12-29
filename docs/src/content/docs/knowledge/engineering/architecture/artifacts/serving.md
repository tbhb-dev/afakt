---
type: Architecture
title: Serving artifacts
description: The address of an artifact, how a person signs in there, what its page may do in the browser, and what a host needs.
x-afakt-id: 01mb1byvvafsn8qrt1nefnq3ga
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-29T17:10:00Z"
tags: [afakt, artifacts, architecture, security]
sidebar: {order: 5}
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/artifact-only-allowed-readers.yaml
    - ../../../../../../requirements/server/artifact-page-no-network.yaml
    - ../../../../../../requirements/server/artifact-page-no-access.yaml
    - ../../../../../../constraints/csp-page-navigation.yaml
    - ../../../../../../constraints/sandboxed-page-cookies.yaml
    - ../../../../../../constraints/cookies-shared-by-ports.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Serving artifacts

A person opens an artifact in the browser that they use for everything else. An agent wrote the page, and that agent may have read something hostile. For that reason, the page gets access only to its own files. The web UI, other artifacts, the previews, and the internet are out of its range, with [three gaps](#gaps-that-stay). The operator has decided that the server sends the files itself, from an address apart from the web UI and the API. The rest of this page is a proposal.

## The address

**Recommendation: each artifact has a host name of its own, and its page is in a closed frame.**

| Server | Address |
| --- | --- |
| On the same computer | `http://ID.artifacts.localhost:8083`, which leads on to [a second name](#a-port-that-nobody-else-had) |
| On a host | `https://ID.artifacts.example.com` |

`ID` is the part of the artifact's ID after `artifact_`. It isn't a secret, because the server checks each request.

The alternatives:

| | A name for each, with a frame (recommended) | A name for each, without a frame | One name for all, with a frame |
| --- | --- | --- | --- |
| Address | `ID.artifacts.example.com` | The same | `artifacts.example.com/ID/` |
| Keeps two artifacts apart | The host name and the frame | The host name only | The frame only. One wrong header, and every artifact can read every other |
| Keeps a page from sending out what it contains | Yes, except for [three gaps](#gaps-that-stay) | No. A script can move the whole tab to another site, with the data in the address | As with the first |
| Data that an older version stored in the browser | None, because the frame can't store any | Stays, and a newer version runs with it | None |
| Shows who made the page, and updates it | afakt's own page around it | Only a script in the agent's page could | afakt's own page around it |
| A page can use the browser's storage | No | Yes | No |
| On a host | An entry in DNS and a certificate for `*.artifacts.example.com` | The same | One name, and an ordinary certificate |

**The frame alone would be enough if nobody ever made a mistake.** With a name for each artifact, such a mistake affects only one. The third way is for a host that can't get a certificate for `*`. The address is the same without a frame, so links still work if that part ever changes.

### Trials in browsers

Chromium 160, Firefox 162, and Playwright's build of WebKit 27.2 each opened a test page with and without a frame, under the same strict policy. That was on Linux, on 2026-12-29.

| What the page tried | Without a frame | In the frame |
| --- | --- | --- |
| `fetch`, an image, `sendBeacon`, a prefetch, a form, or a frame from another site | Refused in all three | Refused in all three |
| Moving to another site, with a script, a link, or a refresh in a `meta` tag | **Worked in all three** | Refused in all three |
| A connection for calls between browsers (WebRTC) | **Worked in all three** | **Worked in all three** |
| `dns-prefetch`, which looks up a name, and `preconnect`, which also connects | **Worked in all three,** though in WebKit `dns-prefetch` not every time | **Worked in all three.** `X-DNS-Prefetch-Control: off` only stopped `dns-prefetch` in Firefox |
| Using the new tab again after a click | Not tried | Refused in all three, but only with the viewer's [`Cross-Origin-Opener-Policy`](#headers) |
| Storage, reading cookies, and a service worker | Storage worked. A service worker did too, because that policy had no `worker-src`. The cookie has `HttpOnly`, so scripts couldn't read it | Refused in all three |
| Its own images, scripts, fonts, data files, and relative links | Worked | Worked, with [the headers below](#headers) |

The frame only works with these details. WebKit refuses to load a data file if the policy says `'self'`, and allows it if the policy has the host's name. All three browsers refused the page's own images and scripts with `Cross-Origin-Resource-Policy: same-origin`, which is the value of the web UI.

A page of one artifact could send a request to another, and the browser added that one's cookie. Requests from the web UI's name or from a preview didn't get it. In WebKit, some requests from inside the frame had the cookie too. The [checks](#requests-that-the-server-allows) refuse each of these requests.

**Nobody has tried the frame in Safari itself yet, or in any browser on macOS or Windows.** That comes before the [build of the listener](index.md#order-of-the-builds). If the frame fails in Safari, Safari only gets downloads, and this design comes back for a new approval.

A variant with a second host name for the files lost. The page could then keep its storage, but WebKit didn't send the cookie from inside the frame.

## The viewer and its frame

The address shows the **viewer**, a small page from afakt. It has one line with the title, the version, and its maker, and below that a frame with the artifact.

1. The browser requests `/`, and gets the viewer. That page is the same for every artifact, without any detail of this one.
2. With both halves of [its session](#halves-of-a-session), the viewer asks `/_afakt/viewer/open` for the artifact. It gets the title, the maker, the version, and a `GRANT`. That's a random value of 128 bits for this session and this version. At another artifact's host name, it doesn't count.
3. Then it adds the frame, with an address that starts with `/_afakt/files/GRANT/`.
4. Inside the frame, the entry file loads its images and scripts with relative addresses. These are below the same `GRANT`.

**The value in the path takes the place of a cookie.** The frame has the attribute `sandbox` without `allow-same-origin`. The browser then treats its page as a stranger to every site, and [a cookie doesn't come with each request](../../../../../../constraints/sandboxed-page-cookies.yaml) from it. Chromium and Firefox left it out for all files in the trial, and WebKit for modules and data files. The page can read the value in its own address. That gives it nothing new, because the value opens only the files of its own version, and only during the session.

**The frame is also what keeps the page in place.** A browser's policy [has no rule for where a page moves itself](../../../../../../constraints/csp-page-navigation.yaml). But the viewer's policy says which addresses its frame may have. The browser checks each move inside the frame against that.

What the viewer does with an entry file depends on its [media type](model.md#media-types):

| Type | In the viewer |
| --- | --- |
| HTML | As a page in the frame |
| Images, also with scripts in an SVG file | In the frame |
| Markdown, text, tables, JSON | As plain text in the frame. Markdown as a formatted page comes later |
| Everything else, also PDF | A button to download it |

**An open page updates itself.** In a visible tab, the viewer checks for a newer version every 5 seconds. If it finds one, it loads the frame again, and the line at the top shows the new number. That clears whatever somebody typed there. A person who opened [a fixed version](#paths) keeps seeing that one.

### Paths

| Path | Answer |
| --- | --- |
| `/` | The viewer, with the entry file of the newest version |
| `/data/tests.csv` | The viewer, with that file |
| `/?version=2`, `/data/tests.csv?version=2` | The same for version 2, also after a newer one |
| `/_afakt/files/GRANT/…` | A file, for the frame only. As a whole page, it leads to the viewer |
| `/_afakt/download/GRANT/…` | A file as a download. It never opens as a page |
| `/_afakt/viewer/…` | The viewer's own files, and its questions for the artifact and the newest version |
| `/_afakt/enter` | The sign-in |

- **A relative link between two files works,** because the paths below `GRANT` are the paths of the version. The address at the top doesn't change with it.
- **An anchor such as `#results` works too.** The viewer passes it on to the frame.
- **For a deleted artifact or an expired version, the viewer's question gets `410`,** and the viewer says so. For a file that the newest version no longer has, it also links to the version that had it.

## Signing in

**The address alone opens nothing.** Each session belongs to one person and [one artifact](../../../../../../requirements/server/artifact-only-allowed-readers.yaml). It can only read. Promoting, changing, and deleting aren't possible at this address.

| From | How |
| --- | --- |
| The command `afakt artifact open ID` | It asks for a one-time code over the server's Unix socket, which shows who runs it. Then it opens the browser through a small private file, as [`afakt web open`](../web-ui/auth.md#sign-in-on-the-same-computer) does |
| The web UI | It asks for the code with its own session, and posts it in a new tab. [Previews](../workloads/network-ingress.md#opening-a-preview) have the same steps |
| A bookmark, a chat, or an agent's answer | With a session, the page opens. Without one, the server leads to the web UI, which sends the person back with a code. Until the web UI has a sign-in, a page of afakt shows the command instead |

1. The code has 128 random bits. It works once, for 30 seconds, and for this artifact only. The server keeps only its hash.
2. The browser posts it to `/_afakt/enter`. That keeps it out of addresses and the browser's history.
3. The server sets a cookie for this host only. Its answer is a small page of afakt that puts a key into the browser's storage. Then it leads on to the page that the person wanted.

### A port that nobody else had

On the same computer, another program could have had port 8083 before, while the server was down. A page from it could have left a [service worker](../web-ui/auth.md#a-fixed-name-and-an-old-page) at an artifact's name, and that could later take the one-time code. **For that reason, the rules of the web UI apply here too:**

- **launchd holds port 8083** on both loopback addresses, also while the server is down. If the server didn't get both from launchd, it refuses to create codes and sessions.
- **People sign in only at a second name,** such as `ID.k3f9.artifacts.localhost`. afakt picks the middle part when launchd starts to hold the port, and again after each time that it let go. The web UI and artifacts have the same one.
- **`ID.artifacts.localhost` leads on to it,** and never gets a code, a cookie, or a detail of the artifact. That's the address for a bookmark or a chat, because it stays the same.
- **`afakt artifact open` and the web UI go to the second name directly.**

Until launchd holds the port, and on a computer without launchd, artifacts have no pages. `afakt artifact download` works everywhere. On a host, nobody else can answer under the name, because it has a certificate.

### Halves of a session

**A cookie alone opens nothing,** as [in the web UI](../web-ui/auth.md#the-halves-of-a-session). [A program on another port can get it](../../../../../../constraints/cookies-shared-by-ports.yaml), if a page sends the browser to the artifact's name there. That program doesn't get the key, which belongs to the name and the port.

With each question, the viewer sends the key as a header. The server compares both halves, and only then gives out a `GRANT`. Files need nothing else. Can the page in the frame read the key? No, because it has no access to the storage. Artifacts and the web UI use the same code for all this.

| The cookie | |
| --- | --- |
| Name | `__Host-afakt-artifact`. Without HTTPS, `afakt-artifact`, because WebKit refuses the prefix there |
| Attributes | `HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/`, and no `Domain` |
| Ends | After 12 hours, or with the web UI's session, the artifact, or the person's right to read it |

- **The web UI's cookie never gets to this address,** because it's another host.
- **Artifacts need a server that knows who asks.** They're never open to a whole private network, unlike the [first version of the web UI](../web-ui/auth.md#without-a-sign-in). On one computer, the command is enough for that, so artifacts don't have to wait for the web UI's sign-in.
- **Sessions are in the server's memory,** as those of the web UI on the same computer. After a restart, a person opens the artifact again. A deployment with more than one server needs them in the database.
- **An agent never opens the address.** It has no session, and a workload [can't connect to the server's address](../workloads/network-ingress.md#agents-and-other-programs-in-the-workload). It uses `af artifact download`.

## Requests that the server allows

The listener has a router and a port of its own, with nothing of the API on it. It checks each request:

| Check | Refuses |
| --- | --- |
| `Host` is the name of an artifact below the domain in the settings, on the same computer with the current middle part. The first name only leads on | A page that points its own name at the server |
| The viewer's questions need the cookie and the key. `Sec-Fetch-Site` is `same-origin` or `none`, except for a link that opens a whole page with `GET` | Requests from another artifact's page, or from a program on another port that has the cookie |
| A file and a download need a valid `GRANT` of this artifact. A file's page only opens in a frame (`Sec-Fetch-Dest`) | A file as a page of its own, outside the frame |
| `POST` only to `/_afakt/enter` | Everything that would change something |

The other direction needs a check too. The web UI's backend already [refuses each request from another page](../web-ui/bff.md#checks-of-each-request), and an artifact's page is one.

## Headers

`HOST` is the artifact's own address, such as `https://ID.artifacts.example.com`. The viewer:

| Header | Value |
| --- | --- |
| `Content-Security-Policy` | `default-src 'none'; script-src HOST/_afakt/viewer/; style-src HOST/_afakt/viewer/; connect-src HOST/_afakt/viewer/; frame-src HOST/_afakt/files/; base-uri 'none'; form-action 'none'; frame-ancestors 'none'` |
| `Cross-Origin-Opener-Policy` | `same-origin` |
| `Cache-Control` | `no-store` |

A file in the frame:

| Header | Value |
| --- | --- |
| `Content-Security-Policy` | `default-src 'none'; script-src HOST 'unsafe-inline'; style-src HOST 'unsafe-inline'; img-src HOST data: blob:; font-src HOST data:; media-src HOST data: blob:; connect-src HOST; worker-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors HOST; webrtc 'block'; sandbox allow-scripts allow-popups allow-popups-to-escape-sandbox` |
| `Access-Control-Allow-Origin` | `*`, because the frame counts as a stranger. Only somebody with the `GRANT` gets an answer at all |
| `Cross-Origin-Resource-Policy` | `cross-origin`, for the same reason |
| `Cache-Control` | `private, no-cache`, with the digest as `ETag` |
| `Content-Type` | The [stored type](model.md#media-types), and `charset=utf-8` for text |

A download has the same policy, `Cache-Control`, and `Content-Type`. It also has `Content-Disposition: attachment`. Without that, an HTML file would open under afakt's own address as a page that looks trusted, right beside the viewer.

All three also have `X-Content-Type-Options: nosniff`, `X-DNS-Prefetch-Control: off`, and `Referrer-Policy: no-referrer`. The last one keeps the `GRANT` out of requests to other sites.

- **The viewer's policy names paths,** because `'self'` would also allow the agent's files. The title, the note, and filenames come from an agent too. The viewer inserts them as text.
- **`Cross-Origin-Opener-Policy` limits a click to one address.** Without it, the page gets a handle to the new tab, and can send content through it again and again. With it, a frame of another origin gets none, as a note in [the HTML standard](https://html.spec.whatwg.org/multipage/document-sequences.html#the-rules-for-choosing-a-navigable) says.
- **A file's policy repeats the sandbox of the frame.** If a file ever opened outside the frame, it would still be a stranger there.
- **Scripts inside the page are fine,** because the whole page is a stranger here.
- **The browser may keep a file, but has to ask each time.** The server then answers `304` without the content, or `410` after a deletion.
- **Go's `net/http` does the rest,** such as parts of a video and conditional requests.

## Limits for a page

| A page can | [A page can't](../../../../../../requirements/server/artifact-page-no-network.yaml) |
| --- | --- |
| Run scripts, and show whatever they draw | Load or send anything over the network by itself. The exceptions are [WebRTC and lookups of names](#gaps-that-stay) |
| Load every file of its own version | Read another version, another artifact, or a preview |
| Open a link in a new tab after a click | Move its own tab to another site, or submit a form |
| | [Call afakt](../../../../../../requirements/server/artifact-page-no-access.yaml), see the web UI, or act for the person |
| | Store anything in the browser, or start a worker |

### Libraries

**They have to come along as files.** An agent puts a library for charts into the folder and refers to it with a relative path. Other systems for such pages allow some well-known hosts for scripts. afakt doesn't (proposed). A request there tells somebody else that a person reads this page now. The library's host could change what a version shows. Without the internet, the page would be empty. Equal files take room only once in a project. A library that builds code from text with `eval` doesn't work.

### Gaps that stay

- **A click.** A page can make its whole area a link. With one click, it can then open another site, with its content in the address. In return, links to sources work. All three gaps matter most for an agent that can't send anything out itself, because of its [network rules](../workloads/network-policies.md).
- **WebRTC.** The policy has `webrtc 'block'` from [the draft standard](https://www.w3.org/TR/CSP3/#directive-webrtc), but all three browsers ignored it in the trial. A page can use it without a click to send some bytes to a server of its choice.
- **Lookups of names.** The policy didn't stop `dns-prefetch` and `preconnect` in any of the three browsers. A page can put pieces of its content into the names that it looks up, also without a click.
- **A page can lie.** It can look like afakt's sign-in, for example. The line at the top always says that an agent made it, and what somebody types has no way out except for the three above.
- **Popups without a click** depend on the browser's own blocker. The trial only covered the frame with a click.

### Artifacts of an agent that can't send anything out

The network filter brings this rule with it. As long as egress is open, an agent can send out its content directly, and the gaps don't add anything. With a profile whose [network rules](../workloads/network-policies.md) close egress, the viewer only shows files that can't make a request. That means plain text and images made of pixels, such as PNG. Markdown and tables appear as plain text. HTML and SVG stay stored, and the viewer doesn't show them, because both can contain scripts or links.

**Each version keeps its rule** in the field `restricted`, also when a person restores it. A promotion, a new profile, or the deletion of the agent doesn't change it. If another agent publishes the next version, that agent's network rules count, because it also read what's in there.

A person can download such a file. Before that, the viewer says that the page can send out its content once it's open. A download has no frame and none of the policy's headers, so it isn't a safer way to look at the file. The operator can allow HTML for one profile.

### Later capabilities

Each would be off, and a person would allow it for one artifact:

| Capability | What it needs |
| --- | --- |
| Data from afakt, such as the state of a pull | Messages from the frame to the viewer. Also a list of allowed questions, and a session with more rights than reading one artifact |
| Calls to tools | The same, with the rights of the person who looks at the page, and a confirmation for each change |
| Stored data | A place in the artifact's record for it, because the frame can't store any |
| Hosts on the internet | A list for each artifact, and a warning for the person |

## Setup on a host

| | On the same computer | On a host |
| --- | --- | --- |
| Setting `artifacts_origin` | `http://artifacts.localhost:8083`, the default | `https://artifacts.example.com` |
| Names | None. Browsers send each name below `localhost` to the computer itself | An entry for `*.artifacts.example.com` in DNS, to the ingress gateway |
| Certificate | None | One for `*.artifacts.example.com`. The free ones [need a check in DNS](https://letsencrypt.org/docs/challenge-types/#dns-01-challenge), which means that the gateway needs access to the zone |
| Listener | `127.0.0.1` and `::1`, port 8083, [both from launchd](#a-port-that-nobody-else-had) | The server's own address on the gateway's network |

- **On a private network, the names lead to its address there.** The entry in the public DNS can have an address that only that network can use. Tailscale offers certificates for [a computer's own name](https://tailscale.com/docs/how-to/set-up-https-certificates). Nobody has tried yet whether it can cover names below that. If it can't, a host on a tailnet needs a domain of its own.
- **The web UI, previews, and artifacts each need a domain that isn't below another one's.** With `afakt.example.com`, `preview.example.com`, and `artifacts.example.com`, a browser keeps their cookies apart. A page can still set a cookie for the whole of `example.com`. The frame prevents that for artifacts, but nothing does for previews. Once more than one person uses a server, artifacts should have a registered domain of their own, like [previews](../workloads/network-ingress.md#separation-in-the-browser).
- **Without `artifacts_origin` on a host, nothing gets served.** The commands still work.

## Tests that have to pass

- The [trial](#trials-in-browsers) as a test in Chromium, Firefox, and WebKit, with each way out as a case of its own, also the known gaps. A new version of a browser that opens or closes one of them fails it.
- The same by hand in Safari on a Mac, before the first release that has the listener.
- A page of one artifact requests another one's files. It gets `403`, also with that artifact's cookie, or with its own `GRANT`.
- A file's address opens as a whole page, and leads to the viewer.
- The one-time code works once, not after 30 seconds, and not for another artifact.
- Another program had the port, and its page left a service worker at the artifact's first name. In all three browsers, the code doesn't get to the worker, and the page opens under the second name.
- An artifact goes while its page is open. The next question of the viewer gets `410`, and so does each file.
- An HTML file whose name ends in `.txt` opens as text.
- The download address of an HTML file saves the file, and no page opens.
- The viewer shows a title, a note, and a filename with HTML in them as plain characters.
- After a click, `window.open` in the page returns `null`.
