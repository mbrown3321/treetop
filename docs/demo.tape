# Records the README GIF with https://github.com/charmbracelet/vhs (2.0 or later).
# From the root of the checkout: vhs docs/demo.tape
Output docs/demo.gif
Set FontSize 16
Set Width 1320
Set Height 680
Set Theme "Catppuccin Mocha"

# Build this checkout and a fresh demo repository, with its stand-in for gh.
# HOME is the demo's folder so that paths read ~/acme.
Hide
Type "demo=$(scripts/demo-repo.sh) && go build -o $demo/../bin/ . && cd $demo" Enter
Wait@60s
Type "HOME=${PWD%/*} PATH=${PWD%/*}/bin:$PATH && clear" Enter
Wait
Show

Type "treetop" Sleep 300ms Enter Sleep 2s
Down Sleep 500ms Down Sleep 500ms Down Sleep 1s
Type "/" Sleep 300ms Type@100ms "feat" Sleep 1s Escape Sleep 700ms
Type "n" Sleep 500ms Type@80ms "feat/search" Sleep 700ms Enter Sleep 2s
Type "p" Sleep 2.5s Type "y" Sleep 2s
Type "?" Sleep 2.5s Escape Sleep 700ms
Type "q" Sleep 500ms
