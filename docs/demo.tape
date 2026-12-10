# Redis TUI Demo — key browser, decoded previews, key detail, grouped keys, and help search
Output "docs/main.gif"

Require ./bin/redis-tui

Set Shell "zsh"
Set FontSize 16
Set FontFamily "FiraCode Nerd Font Mono"
Set Theme "Dracula"
Set Width 1600
Set Height 960
Set TypingSpeed 0.04s
Set Padding 16

# Seed-aware demo config (standalone + cluster)
Hide
Type "export DEMO_HOME=$(mktemp -d) && mkdir -p $DEMO_HOME/.config/redis-tui && cp docs/demo-config.json $DEMO_HOME/.config/redis-tui/config.json"
Enter
Sleep 0.5s
# Force color: agent shells often export NO_COLOR=1 / TERM=dumb
Type "unset NO_COLOR FORCE_COLOR CLICOLOR; export COLORTERM=truecolor TERM=xterm-256color CLICOLOR_FORCE=1 FORCE_COLOR=1"
Enter
Sleep 0.2s
Type "HOME=$DEMO_HOME ./bin/redis-tui"
Enter
Sleep 1.5s
Show
Sleep 2s

# Connect to standalone
Enter
Sleep 2.5s

# Browse: the preview follows the selection
Down
Sleep 0.8s
Down
Sleep 0.8s
Down
Sleep 1.2s

# Hash preview
Type "/"
Sleep 0.3s
Type "user:"
Sleep 0.4s
Enter
Sleep 2s
Down
Sleep 1.5s

# gzip-compressed Kryo payload: decoded preview, then key detail
Type "/"
Sleep 0.3s
Backspace 10
Type "library:"
Sleep 0.4s
Enter
Sleep 2.5s
Enter
Sleep 2s
Down 6
Sleep 1.5s
Escape
Sleep 1s

# Hash whose fields are gzip payloads
Down
Sleep 2.5s

# s2-compressed protobuf
Type "/"
Sleep 0.3s
Backspace 10
Type "pb:s2"
Sleep 0.4s
Enter
Sleep 2.5s

# Group menus by prefix: repeated ids fold into {id}, zstd snapshots decode
Type "/"
Sleep 0.3s
Backspace 10
Type "menu:"
Sleep 0.4s
Enter
Sleep 2s
Type "z"
Sleep 1.5s
Enter
Sleep 1s
Down
Sleep 0.6s
Enter
Sleep 1s
Down 3
Sleep 0.6s
Enter
Sleep 1s
Down
Sleep 2s
Down
Sleep 1.5s
Type "z"
Sleep 1s
Type "/"
Sleep 0.3s
Backspace 10
Enter
Sleep 1.5s

# Searchable command list
Type "?"
Sleep 1s
Type "ttl"
Sleep 2s
Escape
Sleep 0.5s
Escape
Sleep 1s
