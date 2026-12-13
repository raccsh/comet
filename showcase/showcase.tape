# comet showcase - render with:
#   cd showcase && nix develop ..#vhs -c vhs showcase.tape
# the flake puts comet (built from this source tree) on PATH.
# Writes showcase.gif next to this tape.
#
# Story: one very old (Y2K) entry exists; write today's entry, read
# back in time, continue today's entry with a remark, back everything
# up, leave, list the files inside the backup tar, and sign off.

Output showcase.gif

Set Shell bash
Set Width 1280
Set Height 720
Set Padding 40
Set FontSize 16
Set Theme Dracula
Set TypingSpeed 40ms

# pristine state every take: wipe generated demo dirs, restore the seed
Hide
Type "rm -rf demo-bk demo-data && cp -r demo-seed demo-data && clear"
Enter
Show

# --- 1. open comet (menu: New, Read, Backup, Quit) ---
Type "comet -c demo.config.yaml"
Sleep 500ms
Enter
Sleep 2s

# --- 2. New entry: vim opens, write a phrase, save ---
Enter
Sleep 2s

Type "i"
Type "First entry on the new machine. It boots in eleven seconds."
Enter
Sleep 2s
Ctrl+[
Sleep 500ms
Type@300ms ":x"
Sleep 500ms
Enter
Sleep 2s

# cursor still on New entry

# --- 3. Read entry -> the very old one ---
Type "j"
Sleep 500ms
Type "j"
Sleep 500ms
Enter
Sleep 2s

Type "k"
Sleep 500ms
Enter
Sleep 4s

# q closes the pager, back on the list; Ctrl+[ returns to the menu
Type "q"
Sleep 2s
Ctrl+[
Sleep 2s

# cursor sits on Read entry (index 2)

# --- 4. Continue today's entry, add the y2k remark, save ---
Type "k"
Sleep 500ms
Enter
Sleep 2s

Type "i"
Type "Isn't it crazy that Y2K was so long ago?..."
Enter
Sleep 2s
Ctrl+[
Sleep 500ms
Type@300ms ":x"
Sleep 500ms
Enter
Sleep 2s

# cursor still on Continue (index 1)

# --- 5. Backup all entries ---
Type "j"
Sleep 500ms
Type "j"
Sleep 500ms
Enter
Sleep 2s

# --- 6. Quit via the menu ---
Type "j"
Sleep 500ms
Enter
Sleep 2s

# --- list the files in the created backup ---
Type "tar -tf demo-bk/*.tar"
Enter
Sleep 2s

# --- goodbye: typed, never run (Enter would make bash eat it) ---
Type "Happy journaling. Plain text in, plain text out."
Sleep 2s
