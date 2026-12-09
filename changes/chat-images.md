### New

- Images in chat. The web shows the images you attached and the ones the agent wrote or named as
  thumbnails in the conversation (up to 320px, loaded when scrolled into view); a click opens a
  lightbox where Esc closes and the arrow keys step through them. Pasting or dropping an image now
  works on a picked server too: it uploads into the session's folder through
  `POST /v1/sessions/{id}/images`, and `GET /v1/sessions/{id}/image` serves only images under the
  session's folders and the paste folder (never from a session started in the home folder or
  the root), with the daemon token. A session keeps at most 256 MiB of uploaded images.
- The TUI shows each image as a chip, `image name.png 1024x768`. Pointing at it or selecting its
  message opens a preview: kitty graphics in kitty and Ghostty, iTerm2 inline images in iTerm2 and
  WezTerm, truecolor half blocks elsewhere and inside tmux or screen. `ui.images inline` draws the
  pictures in the transcript instead; terminals narrower than 48 columns get the chip alone.
