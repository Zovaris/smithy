---
version: beta
name: smithy-web
description: The web and desktop app of smithy. Bots and code sessions in one row, one conversation in the middle.
# Colours: steel, from apps/web/src/theme/temper.css (--t-* layer). Names match docs/design/tui.md where both have one.
colors:
  light:
    ground:  "#f7f7f6"   # --t-bg
    card:    "#ffffff"   # --t-card
    raised:  "#f0f0ef"   # --t-raised
    line:    "rgb(23 23 23 / 0.09)"
    text:    "#18181a"
    text-2:  "#52525a"
    text-3:  "#66666e"
    accent:  "#c2410c"
    ok:      "#13773a"
    wait:    "#94590a"
    fail:    "#c81e1e"
  dark:
    ground:  "#141415"
    card:    "#19191b"
    raised:  "#232325"
    line:    "rgb(237 237 237 / 0.08)"
    text:    "#ededed"
    text-2:  "#a1a1a6"
    text-3:  "#8e8e94"
    accent:  "#f2762e"
    ok:      "#4cc38a"
    wait:    "#e3b341"
    fail:    "#ee6366"
  mix: {hover: "6% of text", chosen: "9% of text"}
  series: ["#338ced", "#e76624", "#00a888", "#d28e05", "#e24d8b", "#0aac23"]   # dark; fixed order
typography:
  sans: {fontFamily: "Geist, system-ui", fontSize: 15px, lineHeight: 1.6}
  mono: {fontFamily: "Geist Mono, ui-monospace", fontSize: 13px}
  sizes: {page: 28px, dialog: 17px, group: 15px, body: 15px, control: 14px, second-line: 13px, smallest: 12px}
rounded: {badge: 7px, button: 10px, row: 12px, capsule: 14px, card: 20px, dialog: 22px, face-tile: "30%"}
sizes: {page: 960px, chat: 720px, capsule: 40px, capsule-item: 32px, button: 34px, row: 44px, touch: 44px}
motion: {out: "cubic-bezier(.2,.8,.2,1)", spring: "damping 0.86, as linear()", reduced: "no movement, same states"}
---

# smithy web design

This is the design of the new web and desktop app. It lands with the app it describes; until then
the released app still looks like the previous version of this file (in git history).

## The idea

A workshop with people in it. Bots and code sessions stand in one row at the top, whoever you talk to
is in the middle, and everything else comes to you when you ask for it. The interface is quiet so that
three things stand out: who is there (faces), who needs you (yellow), who works (orange).

Rules that decide the rest:

1. **The conversation is the centre.** No sidebar takes its place. Panels open beside it, never over it,
   and only when there is room.
2. **Same thing, same shape.** A list looks like a list on every page. If a page needs something new, it
   goes to Components first and every page can use it.
3. **Nothing is only on hover.** What a pointer shows, a tap or the keyboard shows too.
4. **No harness is special.** Its name, mark, models and limits come from data. No screen asks "is this Claude".
5. **Say what is true.** No invented numbers, no "thinking about your idea". If something is not known, leave it out.

## Layout

| Piece | Rule |
|---|---|
| Top bar | Two capsules of the same height (40px, items of 32px) at the ends and the row of faces in the middle. Capsules, faces and the window buttons share one centre line. On the desktop app the left capsule starts after the window buttons |
| Left capsule | Logo (home) and the project or machine, with a dot: green connected, red not |
| Right capsule | Subscription limits as rings, what waits for you, search, everything else |
| Row of faces | Bots, a line, then code sessions. Those who need you first, then who works, then the last used. As many as fit; the rest are under "+N". It never scrolls sideways on a computer |
| Page | One width, 960px, and the title always at the same height and left edge. Home and chat are 720px. Settings moves right to leave room for its list |
| Beside the chat | A narrow rail of icons with names on the right; one opens the panel. Under 1000px it is a sheet from the bottom |

Going home to a chat, the composer travels to its new place and keeps the text and the caret. Going
back half way turns it around. A page never waits for an animation: the new one is there and the old
one fades over it in 110ms.

A chat keeps the reader's place: it follows the newest only from the end, opens where it was left, and
folds what goes away. What you send while it works waits under the working line until its turn.

## Boxes and rows

Every list is a **Box**: a title (15px, 600) above a card (20px corners, one hairline around), with a
short fact or one action at the right of the title.

- A row is a picture, a name with one line under it, and its values at the right. Rows are divided by a
  hairline, never by a gap or a second card.
- Values sit in columns with a fixed width, so numbers, states and ages line up from row to row. The
  menu is always last and ends on the same line in every row.
- In a panel the same thing is a **Group**: smaller title in grey, card without a hairline.
- Up to three totals go in tiles over the list. More than three is a page of its own (Stats).
- Activity is **small squares**: hours in Stats, the last 14 runs in Automations, tasks in Bench, the
  steps of a task on the Board. Grey is normal, red is a failure, empty is nothing.
- A page with nothing says what will be there and offers the first step.

## Decisions

The most important piece: a bot or a session cannot go on without you.

- It says **who** asks (face, with the kind of question on its corner), **what**, the **facts** you need
  to decide, and the answers. The main answer is first in a card and last in a row, always filled.
- An answer is a verb with its icon: Merge, Commit, Not yet. For options with text, each is a card with
  6px between them, the recommended one says so, and one button sends the choice.
- In a chat it is docked on the composer. On the home and in Decisions it is a row, answered there. In
  full screen it is large.
- "Later" keeps it. A question you skip can always be brought back. Text you type never answers by accident.

## Notices

Our own, no library. They come from the tile of whoever sends them, at the top, over the content.

- They pile: the newest in front, two more show their edge behind (11px lower and 5% smaller each).
- Pointing at the pile, a tap or the keyboard opens it as a list and stops every clock.
- A flick up or to a side sends one away. When one leaves, the next moves up at the same time.
- 5 seconds each; one that is in progress stays, and turns into its result in place.
- They show over an open window too, and a screen reader hears each one once.
- What can be undone is done at once, with Undo in the notice. Only what cannot be undone asks first.

## Not connected

The colour leaves: background, faces and forge go grey, the dot turns red, and it says so inside the
composer, with a sleeping smithy, the seconds until it tries again and "Try now". You can keep writing;
only sending waits. When it is back the colour returns and a notice says it.

## Movement

| What | How |
|---|---|
| A choice (tabs, segments, lists of sections, the row of faces) | One mark behind the chosen item that slides to the next. It never blinks off and on |
| The pointer over a list or a group of buttons | One mark for the group, that follows the pointer from item to item |
| Menus | Grow from the button that opens them (340ms in, 120ms out). Arrows turn |
| Windows, search, review | Leave the way they came, faster than they came (130 to 180ms) |
| Sections that open | With their height |
| A row that goes or arrives | Folds or opens its room, and the ones below follow |
| Tabs with content | The content comes from the side of the new tab |

- Only `transform` and `opacity`, except a height that folds. Always from where it is now, so a second
  click turns it around.
- A list that is filtered or typed into does not animate. Neither does anything done with the keyboard
  many times in a row.
- With reduced motion (system or `ui.reduce_motion`) nothing moves and every state still shows.
- CSS and the Web Animations API are enough. Do not add an animation library.

## Faces

A bot is a drawn face: 30 shapes, 30 pairs of colours, 15 hairs, 15 eyes, 15 mouths and 5 extras. Its
name chooses one that no other bot has, and you can change it. The 8 older `face:` names stay valid.

- A face moves for a reason: it blinks now and then, looks at you when you point at it, breathes while it
  works, closes its eyes when it is off. Not all at once, and never flickering. Appearance has a switch that
  keeps faces still on this device; their expressions stay.
- A session has the mark of its harness on a tile, never a face. That is how you tell them apart.
- No animals, no hearts, no emojis.

## Backgrounds

Home has one of four: Glow (from the colours of the bot you talk to), Painting, Lines, or none. The
centre stays clean so text reads. In full screen the forge always burns: calm while nobody works, higher with each one who does. In a chat, it burns at both sides, low while nobody works, never behind the text; it can be put
out, and there is a full-screen view of it. All are drawn on the graphics card at 24 frames a second
(30 while a face moves: all endless motion goes by one clock, `kit/beat.ts`, so nothing runs at the rate of the screen),
stop when the window is hidden, and stay still with reduced motion.

The ground colour comes from the theme token in both modes. Check each background in light too.

## Colour

- Colours only from tokens. `temper.css` keeps the same values as `theme.go`; change both in one PR. The
  themes of `ui.theme` (frost, plum, moss, dune, dusk, rose, flexoki, tinta) change the accent layer.
- Yellow is "needs you", orange is "working", red is "failed", green is "done" or "on". They are not
  used for anything else, and each has a word or an icon with it.
- The filled button is the text colour on the ground colour, one per group. Orange is for sending.
- Charts use the series in its fixed order. An agent keeps its colour on every page.
- Text clears 4.5:1 and signals 3:1 on every surface, in every theme and mode (`contrast.test.ts`).

## Icons

- [Lucide](https://lucide.dev) (ISC) for every icon: 24px grid, 1.75 stroke, round ends. Do not draw one.
  If it is missing there, choose another idea. Only the ones in use go in the build.
- Other products (Gmail, Linear, GitHub) use their mark from [Simple Icons](https://simpleicons.org)
  (CC0), in one colour on their tile. No mark there (Slack): a neutral Lucide icon.
- Harnesses: see Agent marks.
- An icon alone sits at the exact centre of its button; with words, both share the centre line and the
  room is the same at both ends. This is measured, not judged by eye (see Verification).
- An icon alone has a label and a title. Buttons that answer or start something have icon and word.

## Words

English, plain and short, sentence case. The useful fact first. No exclamation marks, no em dashes, no
emojis, nothing about the machine's feelings. A button is a verb. An error says what happened and what
to do. The person's own text and the bot's answers keep their language.

## Phone

- The capsules lose their surface, and Home, Code, Decisions and Bots are tabs at the bottom.
- 44px for anything you touch, 16px in any field, `100dvh`, and room for the notch. A button may be drawn
  smaller: the touch around it is still its own.
- A tap outside a menu only closes it. What was under the finger is not pressed.
- Fills for the pointer go inside `@media (hover: hover)`: a phone would leave them lit.
- Columns that do not fit leave, in this order: activity squares, lines changed, pull request. Name, state and
  menu always stay on one line. No page scrolls sideways.
- The panel, the review and the menus come from the bottom.

## Pages

| Page | What it is for |
|---|---|
| First questions | Once, before the first Home: your name, how to talk to you, what you work on. Each can be skipped |
| Home | Say what you want, to a bot or a new session. Under it, what waits for you and what is recent |
| Decisions, Sessions, Bots, Projects | One list each, with search. Background runs are a list of their own at the end of Sessions |
| Board | What is being worked on now, large and first. Next, in order, and done under it |
| Plans | Why a plan exists, the conversation it came from, and its tasks: Start on the ones that can, what the others wait for |
| Automations | Today as a line of time, then routines with their last runs, then what bots wait for |
| Memory | What was learned and waits for your yes, then what is kept, by project |
| Agents, Skills, Tools, Apps | What smithy can use, who uses it, how much, and a switch |
| Stats | What was done in the last 24 hours, 7 days or 30 days, and what works now |
| Usage | What is left of each subscription, and what each hour, day, agent and model cost |
| Bench | The same 20 tasks with your skills and without them, to know if they are worth their tokens |
| Settings | One list of sections; a row is a name, one line of help and its control |
| Components | Every piece on one page. Start here to build a screen |

## Keyboard and screen reader

- The ring shows where the next key goes, never on something you did not choose. A window that opens
  takes the focus itself, or gives it to its first field where there is a keyboard.
- What closes gives the focus back to what opened it, unless you went on to somewhere else.
- Escape closes the last thing opened and only that. The arrows, Home and End move in a menu; Tab past its
  end closes it. A menu opens upwards when it would not fit under its button.
- With the system's own colours (`forced-colors`) edges say what is a control and what is chosen.

## Do and don't

| Do | Don't |
|---|---|
| Use a Box for a list | Invent a card for one page |
| Move one mark | Fade two backgrounds |
| Put the fact in the row | Hide it in a tooltip |
| One filled button per group | Two that compete |
| Leave 6px or more between options | Let options touch |
| Name a class for its component | Reuse a class name for a thumbnail and the real thing |

## Verification

`bun` checks in `apps/web/`, then a browser at 390, 1024, 1280, 1440 and 1920px, light and dark:

- every icon within 0.75px of the centre of its button, on every page;
- no text covered or cut, no sideways scroll, titles at the same height;
- each face stays the same drawing while it works;
- turning back half way through a change lands in the right place, with the draft kept;
- the first load stays inside its budget: backgrounds, faces' editor and pages load when needed.

If this file and the screenshots disagree, fix one of them in the same PR.

## Logo

The smithy mark is smithy-web's mark: an anvil with a diamond on top, one solid shape in one colour
(`#ff7b40`), on a 36 grid, with no gradients. The app draws it as `Mark` in `components/icons.tsx`,
and the favicon is the same SVG. The PNG and ICO app icons are the mark at half the width of a dark
tile, made by `apps/web/scripts/icons.mjs`: the desktop badge is `#1d1d20` on the 824px macOS grid
with transparent corners, the web icons are full-bleed `#141415`. The TUI's wordmark is text pixels
and does not draw the mark.

## Agent marks

A chat avatar shows the harness's mark: one monochrome path in `currentColor` (no brand colours),
from `apps/web/src/components/marks.tsx`. An agent that runs on an API key shows the mark of its service, on
the Keys page too. One without a mark (FreeHand, a provider of your own, anything new) shows two letters:
never draw one by hand. The TUI keeps the agent's name: it has no text equivalent.

| Harness | Mark | Source | License |
|---|---|---|---|
| claude | Claude | Simple Icons 16.39.0 `claude` | CC0-1.0 |
| codex | Codex | LobeHub icons-static-svg 1.107.0 `codex` | MIT |
| opencode | opencode | Simple Icons 16.39.0 `opencode` | CC0-1.0 |
| agy | Antigravity | LobeHub icons-static-svg 1.107.0 `antigravity` | MIT |
| copilot | GitHub Copilot | Simple Icons 16.39.0 `githubcopilot` | CC0-1.0 |
| grok | Grok | LobeHub icons-static-svg 1.107.0 `grok` | MIT |
| cursor | Cursor | Simple Icons 16.39.0 `cursor` | CC0-1.0 |
| pi | Pi | Simple Icons 16.41.0 `pi` | CC0-1.0 |
| qwen | Qwen | Simple Icons 16.41.0 `qwen` | CC0-1.0 |
| dsh, api:deepseek | DeepSeek | Simple Icons 16.41.0 `deepseek` | CC0-1.0 |
| api:anthropic | Anthropic | Simple Icons 16.41.0 `anthropic` | CC0-1.0 |
| api:gemini | Google Gemini | Simple Icons 16.41.0 `googlegemini` | CC0-1.0 |
| api:ollama | Ollama | Simple Icons 16.41.0 `ollama` | CC0-1.0 |
| api:openrouter | OpenRouter | Simple Icons 16.41.0 `openrouter` | CC0-1.0 |
| api:openai | OpenAI | LobeHub icons-static-svg 1.107.0 `openai` | MIT |

LobeHub icons are MIT (github.com/lobehub/lobe-icons). The marks are trademarks of their owners and
only name the harness or the service a session runs on.

