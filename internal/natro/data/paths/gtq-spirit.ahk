; Go to Spirit Bear (between Pepper Patch and Coconut Field, in front of the Extreme Memory Match)
; Same route as gtc-extrememm.ahk, then a final step to Spirit Bear.
; >>> TUNE the last lines if you don't end up next to Spirit Bear <<<
nm_gotoramp()
Send "{space down}{" RightKey " down}"
Sleep 100
Send "{space up}"
Walk(2)
Send "{" FwdKey " down}"
Walk(1.8)
Send "{" FwdKey " up}"
Walk(30)
send "{" RightKey " up}{space down}"
HyperSleep(300)
send "{space up}"
nm_Walk(4, RightKey)
nm_Walk(5, FwdKey)
nm_Walk(3, RightKey)
send "{space down}"
HyperSleep(300)
send "{space up}"
nm_Walk(6, FwdKey)
nm_Walk(2, LeftKey, FwdKey)
nm_Walk(8, FwdKey)
Send "{" FwdKey " down}{" RightKey " down}"
Walk(11)
send "{space down}{" RightKey " up}"
HyperSleep(200)
send "{space up}"
HyperSleep(1100)
send "{space down}"
HyperSleep(200)
send "{space up}"
Walk(18)
send "{space down}"
HyperSleep(200)
send "{space up}"
Walk(26)
Send "{" FwdKey " up}"
Send "{" RightKey " down}"
send "{space down}"
HyperSleep(200)
send "{space up}"
Walk(15)
Send "{" RightKey " up}"
; --- final step to Spirit Bear ---
nm_Walk(9, BackKey, LeftKey) ; back-left off the Extreme Memory Match ledge (1st test: ended just right of him)
nm_Walk(4, LeftKey) ; over to Spirit Bear
nm_Walk(6, BackKey) ; through him and onto the white circle
Sleep 1000
