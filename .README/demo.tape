Output .README/demo.gif
#Output .README/demo.ascii

Set Width 1200
Set Height 450
Set Padding 5
Set FontSize 20
Set TypingSpeed 100ms

Type@50ms "./jqcompletion data/sample.json"
Sleep 500ms
Enter
Sleep 2s

# Complete a key
Type "lev"
Sleep 1s
Tab
Sleep 1500ms
Ctrl+U
Sleep 1s

# Accept the row with the pipe key and see the length
Type "det"
Sleep 1s
Type "|"
Sleep 2s

# Complete builtins and see the output while you type
Type "map"
Sleep 700ms
Tab
Sleep 700ms
Type "sel"
Sleep 700ms
Tab
Sleep 700ms
Type '.size == "big"'
Sleep 2500ms
Ctrl+C
Sleep 3s
