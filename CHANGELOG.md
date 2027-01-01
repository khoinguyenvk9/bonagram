# Changelog

Tiếng Việt: [CHANGELOG.vi.md](CHANGELOG.vi.md)

## Unreleased

- A 48-second demo video at the top of the README (`scripts/video.sh`, drawn from sample data).
- Reaction notices in private chats no longer repeat the name ("Minh Anh thả ♥ vào: …"); in groups they read "Nhóm · Bình thả ♥ vào: …", like message notices.
- `Ctrl+N` / `Ctrl+P` only glance at a chat: it is marked read only if you stay on it for 1.5 s (stepping through chats used to mark every one of them read, on the phone too).
- Opening a chat with unread messages starts at a *Tin chưa đọc* line above the first of them, not at the bottom.
- Messages that arrive while you read further up show *↓ 3 tin mới bên dưới* above the message box (click it to go down).
- The chat list appears after the first 100 chats load; the rest (and forum topics) follow. A chat still loading says *Đang tải tin nhắn…*, and replies to older messages fill in their quote after the page shows instead of holding it back.
- Scrolling up loads older messages a screen before the top, so the wheel no longer stops at every page.
- `↑` in an empty message box selects the last message (like `Ctrl+B`).
- The address of a link behind words is no longer written after them; it shows in the title bar while the mouse is over the link.
- Media labels are in Vietnamese (`[ảnh]`, `[tệp]`, `[vị trí]`…), ❤ is drawn as an emoji, and the key hints under the message box no longer cut a word in half.
- Chat folders switch with `Ctrl+Shift+↓` / `Ctrl+Shift+↑` (as in Telegram Desktop); `Ctrl+L` now redraws the screen.
- Fixed: a picture that would not download left *Đang tải ảnh…* in the title bar for good. A download that gets no data for 60 seconds now stops and says why.
- *Lưu ảnh* in the message menu, and `S` while viewing a picture, save it into the downloads folder. `BONAGRAM_DOWNLOADS` sets one folder for everything the app saves (created if missing).
- The picture viewer zooms: `+` / `-` up to ×8, the arrows move over the picture, `0` fits it again.
- `Esc` with nothing left to cancel closes the open chat, as in Telegram: its messages are off the screen and the draft is kept.
- Dragging the mouse marks message text only (no names, times, read marks, day lines, quotes, file cards or code-block titles), and code is copied as written.
- A click in the messages and on the *Tệp* / *Gửi* buttons acts when the button is let go, so starting a drag no longer selects a message or opens its photo.
- A message that could not be sent comes back into the message box (with its reply and mentions); when you are already writing something else it stays in the list, marked *chưa gửi được*.
- Notices: an error no longer hides what comes after it, a long one continues on a second row, and Telegram's wait and time-out errors are said in Vietnamese.
- Opening a chat, searching and loading older messages give up after 30 seconds without an answer instead of waiting for ever; an empty chat says whether it is loading, failed or really empty.
- Fixed: the photo of an old message could not be opened once its file reference had expired.
- Bots: the buttons under a bot's message can be clicked (the bot's answer shows as a notice or an alert box, link buttons open their address, copy buttons copy), the keyboard a bot offers stays above the message box (a click on its title folds it) and sends the button's text, and typing `/` suggests the bots' commands. Buttons that need the Telegram app (mini apps, games, payments) only say so.
- Suggestions (`@` members, `/` commands, `:` emoji) are a list right above the message box, one per row, with the matching letters highlighted; they can be clicked, and the messages no longer move when the list opens. Emoji are now chosen with `↑` `↓` instead of `←` `→`.
- A name tagged in the message box is drawn in amber, so you can see that the person will be notified.
- A message that mentions or answers you is announced even when its chat is muted, and the chat list marks it with `@`.
- An archived chat comes back into the list when a new message arrives in it (before, that message was dropped without a word), and `Ctrl+K` finds archived chats by name.
- After a long sleep the app no longer leaves a gap in a chat: when Telegram cannot replay everything that was missed, the chats concerned are read again.
- A lost connection is said in the bottom row, and a message still on its way shows `◷` instead of `✓`.
- Voice messages play inside the app (mpv, `afplay` or `ffplay`); `Ctrl+X` stops one.
- Polls show their options and results and can be voted in, with a click or from the message menu.
- Unsent text is kept when the app quits.
- Muting, pinned chats and the Archive follow what you change on your other devices.
- `Ctrl+K` also searches the messages of every chat: they are listed under the chats and people found, and choosing one opens its chat at that message, without marking anything unread there as read.
- Several messages at once: `Space` (or *Chọn* in the message menu) marks messages, then `F` forwards, `C` copies and `D` deletes all of them.
- `Ctrl+U` twice in a row clears the whole message box, also a text of several lines (`Ctrl+Z` brings it back).
- When the app hangs for 2 seconds or more, it writes where it is stuck and how busy the machine is to `~/.config/bonagram/stall.log`, so the reason is not lost when it has to be quit.
- macOS: the session file is encrypted with a key kept in the Keychain (`session.enc` replaces `session.json` at the first start; you stay signed in). A copy or backup of the config folder no longer opens the account. Older versions cannot read it: going back to one means signing in again.
- Security: a sticker or picture of a few bytes that claims a huge size no longer fills the memory; it is not decoded.
- Security: received files carry the mark browsers put on downloads, so macOS and Windows check a program before its first run. Files saved by older versions are not marked.
- Security: copied text no longer contains control and invisible characters that the screen does not show.
- Security: `brotli` and `klauspost/compress` updated for published vulnerabilities (in code the app does not use).

## v0.6.0

- Searching a chat (`Ctrl+F`) has its own field in the chat header, so the message box keeps what you were typing; matches are highlighted in the results (case and accents ignored).
- Reactions to your messages ring the bell and show a notice like new messages ("Lan thả ❤ vào: …"), once each; muted chats stay quiet.
- Notices of group messages say who wrote them ("Nhóm · Lan: …"; the desktop notification is titled with the group, text "Lan: …"), like Telegram.
- Fixed: the search crashed the app when a match sat after accented Vietnamese text.
- Fixed: reactions to your messages stayed unread after the app restarted when a chat had many of them (only the first batch was marked read).

## v0.5.0

- Forwarding opens a popup with a search field and the chats: a click or Enter only marks the target, a second Enter (or the *Gửi tới …* row) sends. One click in the chat list used to send at once, so messages went to the wrong person.
- `Ctrl+V` attaches the picture on the clipboard (a screenshot), and files dragged onto the terminal (also the screenshot thumbnail) are attached at once instead of their paths being typed. Text typed before stays as the caption.
- File captions keep their formatting (`**bold**`, `` `code` ``, links), like text messages.

## v0.4.0

**Files and video**
- Sending and downloading files show their progress (percent and size) in the title row; `Ctrl+X` cancels the newest transfer. Files over Telegram's limit (2 GB, 4 GB with Premium) are refused before uploading, and failed sends now say why.
- mp4/mov/m4v files are sent as videos that play inside Telegram (duration, size and streaming read from the file; a cover picture when `ffmpeg` is installed).
- Pictures sent "as a file" (uncompressed) show a preview under their file card.

**Chats**
- Chat folders as tabs above the list (`Ctrl+L` or a click to switch, unread counts per tab); the tab row scrolls sideways with ‹ › or the wheel when it does not fit.
- Right-click a chat › Thư mục adds it to or removes it from a folder (saved to Telegram, so other devices follow).
- "Đang soạn tin…" (and recording, sending a photo, …) in the chat list and the chat header; others see when you type. Online status ("đang hoạt động", "hoạt động 5 phút trước") under a person's name.
- ✓/✓✓ for your last message in the chat list.

**Reading**
- Right-click a message › Ai đã thả react: who reacted with what, filtered by emoji; a click opens the chat with that person. Read only; in groups only where Telegram allows it, not in channels.
- ←/→/Backspace/Delete in the message box step over a whole character (accents typed as separate marks, emoji sequences).

**Docs**
- Linux install section (prebuilt binaries checked on Ubuntu, Fedora and Alpine); five more screenshots (menu, reactions, folders, upload, rail).

## v0.3.0

**New look** (from a design canvas)
- Graphite palette with one amber accent; "Bonagram" and the unread count above a borderless search field; a one-line chat header.
- Your messages sit in a warm block with the time and ✓✓ under it; each day starts with a "─── Hôm nay ───" line; reply quotes have a bar in the author's colour; reactions are chips; file and location cards are one line.
- A rounded message box with paperclip and send buttons; the bottom row shows key caps for what is open, spelled the macOS or Windows/Linux way, in place of the English key bar.
- A window too narrow for the list (under 76 columns at the default width), or dragging the divider all the way left, folds the chat list into a rail of coloured initials with unread counts and the name on hover.

**Messaging**
- Read marks: `✓` when sent, `✓✓` once read, updated live.
- Multi-line message box: `Alt+Enter`/`Ctrl+J` for a new line, pasted text keeps its lines, the box grows up to 6 rows, `↑` `↓` move between rows, a click places the cursor, `Ctrl+Z` undoes. The real cursor follows it for Vietnamese input methods.
- Emoji suggestions: `:` + a name (`:haha`, `:camon`), inserted with `Tab`/`Enter`.
- Right-click a message: quick reactions on the top row (one click, or keys 1–7), then reply, copy, pin, forward, edit, delete, links and files, each with a Nerd Font icon and its key (`BONAGRAM_ICONS=off` drops the icons).
- Pin and unpin messages (groups: notify or silent; private chats: for both or only for you).

**Chats**
- `Ctrl+K` also searches Telegram (people, groups, channels by name or `@username`) from 3 letters on, to message someone not in your list yet.
- Right-click a chat: pin or unpin it, mute or unmute it, delete it (your side only, or for both) or leave the group.
- Reads made on another device lower the unread counts at once.

**Reading**
- A click on a reply's quote jumps to the message it answers; a click on the pinned row jumps to the pin, then to the older ones (`Ghim 1/3`). Messages that are not loaded open with their surroundings.

**Performance**
- Faster than v0.2.1 despite the new look: redrawing a 500-message chat 1.15 ms (v0.2.1: 2.3 ms), one frame 0.10 ms (0.21 ms), a key typed into a 5,500-character draft 0.29 ms.

**Docs**
- README rewritten in both languages: highlights, a quick start, a table of contents, usage grouped by task, grouped key tables, and corrected details.

## v0.2.1

- Faster redraws: message bodies and reply quotes are drawn once and reused until they change. Redrawing a chat of 500 messages takes about the same time as in v0.1.0 (2.3 ms vs 2.1 ms in the benchmark), although every reply now shows a quote and text is formatted.
- `bench_test.go`: benchmarks of drawing a 500-message chat (`go test -run TestPerfHeap -v -bench . -benchmem`).
- Measured again on a real account (README, "Memory, CPU and disk"): idle CPU and scrolling cost are as in v0.1.0; with photo previews on, RSS is about 60 MB once a chat with photos is open (physical memory 18 to 20 MB). No leftover process after Ctrl+Q in 30 tries.
- This changelog.

## v0.2.0 (changes since v0.1.0)

**Reading**
- Every reply shows who and what it answers (`↪ Name: "text"`); a replied-to message older than the loaded ones is looked up once per page.
- In groups, a live message whose sender is missing from the update no longer shows the group's name: it takes the sender's name from earlier messages, or reads the chat again.
- Received formatting is drawn: bold, italic, underline, strike, spoiler (dimmed), inline code, mentions and hashtags.
- Links are blue, open with a click, are underlined while the mouse is over them, and are OSC 8 hyperlinks (Cmd/Ctrl+click in terminals that support it). The address behind a hidden link is written after its words.
- Files are drawn as cards with a coloured type badge, name and size; videos and audio show their length. Labels elsewhere say what the media is (`[file] a.pdf · 2.3 MB`, `[voice] 0:12`, `[location]`, `[contact]`, `[poll]`); link previews no longer add `[media]`.
- Static stickers are drawn in the message list.
- Locations are cards with a link to Google Maps.
- Messages deleted by others stay on screen until a restart (on purpose).

**Writing**
- `@` in a group suggests members (asked from the server only when `@` is typed); people without a username are mentioned with an entity.
- Formatting by marks: `**bold**`, `__italic__`, `~~strike~~`, `||spoiler||`, `` `code` ``, ```` ``` ```` blocks, `[words](https://url)`. Editing a message turns its formatting back into marks.
- `/position lat, long` (or `/vitri`, or a pasted Google Maps link) sends a location.

**Finding and copying**
- `Ctrl+F` searches the text of the messages of the open chat or topic; `Enter` on a result loads the messages around it.
- Drag the mouse over messages to select text; releasing copies it.
- `L` on a message copies its links.

**Files, images, video**
- `Enter` on a file saves it in `~/Downloads` (no overwriting), opens known harmless types and shows anything else in the file manager. Errors stay on screen; an expired file reference is refreshed and the download retried. A click on a file only selects it.
- The full-screen image viewer also works with the iTerm2 protocol (iTerm2, WezTerm, mintty, Rio, VS Code) and Sixel (foot, Windows Terminal 1.22+, Konsole, mlterm, contour). `BONAGRAM_IMAGES` accepts `kitty`, `iterm`, `sixel`, `blocks`.
- Videos and GIFs play inside the terminal with mpv when it is installed (Kitty graphics, Sixel or text cells), otherwise in the system player.

**Fixes**
- Reactions you add show at once; clicking a message selects it for actions without Ctrl+B; clicking the input box while selecting returns to typing.
- Windows: files and links open with `rundll32` (it called `xdg-open`).

**Known limits**: see "Limitations" in the README. Not tried against a real account yet: the iTerm2/Sixel viewer, mpv playback, sending a location, sending formatting, Ctrl+F, file downloads.
