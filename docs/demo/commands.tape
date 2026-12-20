Output docs/demo/commands.gif
Set Shell bash
Set FontSize 20
Set Width 1000
Set Height 500
Set Padding 20
Set Theme "Catppuccin Mocha"
Set TypingSpeed 40ms

Hide
Type "source docs/demo/setup.sh && clear"
Enter
Type "gh openapi init --title 'Pet Store' --component Pet --component Order >/dev/null && clear"
Enter
Sleep 300ms
Show
Type "gh openapi api add petstore ./openapi.yaml"
Sleep 400ms
Enter
Sleep 2s
Hide
Type "clear"
Enter
Show
Type "gh openapi petstore pets --help"
Sleep 400ms
Enter
Sleep 2500ms
Type "gh openapi petstore pets create --name Rex --price 12.5 --dry-run"
Sleep 400ms
Enter
Sleep 4s
