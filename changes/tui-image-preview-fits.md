### Fixed

- The TUI image preview's frame now hugs the picture in WezTerm, iTerm2, kitty and Ghostty: no
  empty bands beside the image, the title sits inside the frame, and no chat text shows through or
  beside the box.

### Details

- The TUI asks a graphics terminal for its cell size (CSI 16 t) and sizes the popover from the
  image's pixels and that cell shape (2:1 until it answers), then draws the picture into exactly
  that many cells (iTerm2 `width`/`height` in cells, kitty `c`/`r`) after painting every cell of
  the box with the frame background. The box starts one column before the chat text.
