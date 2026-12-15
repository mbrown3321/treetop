# Record the README GIF with https://github.com/charmbracelet/vhs:
#   scripts/demo-repo.sh /tmp/treetop-demo && vhs docs/demo.tape
Output docs/demo.gif
Set FontSize 16
Set Width 1300
Set Height 560
Set Theme "Catppuccin Mocha"
Hide
Type "cd /tmp/treetop-demo/acme && clear" Enter
Show
Type "treetop" Sleep 300ms Enter Sleep 1.5s
Down Sleep 600ms Down Sleep 600ms Down Sleep 800ms
Type "/" Sleep 300ms Type "feat" Sleep 1s Enter Sleep 500ms Escape Sleep 800ms
Type "n" Sleep 400ms Type@80ms "feat/search" Sleep 800ms Enter Sleep 1.5s
Type "p" Sleep 2s Type "y" Sleep 1.5s
Type "?" Sleep 2.5s Type "x" Sleep 800ms
Type "q"
