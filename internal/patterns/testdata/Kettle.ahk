/**
 *  @Description Kettle - A simple pattern for Pine. Rewritten in plain steps for Lune (same moves; digi stops follow the slot option).
 *  @author Dully176
 *  @version 0.1.0
 *  @Settings {"Name":"Pine Tree","Pattern":"Kettle","DriftCheck":0,"PatternInvertFB":0,"PatternInvertLR":0,"PatternReps":1,"PatternShift":1,"PatternSize":"M","ReturnType":"Walk","RotateDirection":"Right","RotateTimes":4,"SprinklerDist":7,"SprinklerLoc":"Upper Left","UntilMins":10,"UntilPack":95}
**/
; Kettle - a pattern for Pine Tree, by Dully176 (v0.1.0, 9/6/2025).
; Rewritten in plain steps for Lune; the moves are the same as the original with digiStops off.
; Original settings: Pine Tree, Upper Left sprinkler at distance 7, rotate right 4 times.
; digistops (on/off) comes from Lune's "Digi stops" slot option: stop over Digital Bee tokens
cornerFDC := 0.3          ; correction when walking towards the corner
diaMaskOffset := 1.5      ; how far to step off the Diamond Mask wall
diaMaskDriftComp := 2     ; extra distance when walking into that wall
honeyBeeOffset := 1.5     ; how far to step off the Honey Bee wall
honeyBeeDriftComp := 2    ; extra distance when walking into that wall
l := 6.25                 ; long walk
if (digistops) {
	honeyBeeOffset := 1
	honeyBeeDriftComp := 4
	l := 6
}
s := l/4                  ; short walk
h := l/2                  ; half walk
Send "{" RotUp " 4}"
Sleep 45
loop 2 {
	nm_Walk(h, LeftKey)
	Sleep 20
	nm_Walk(s, FwdKey)
	Sleep 20
	nm_Walk(l, RightKey)
	Sleep 20
	nm_Walk(s, FwdKey)
	Sleep 20
	nm_Walk(l, LeftKey)
	Sleep 20
	Send "{" RotLeft " 1}"
	Sleep 35
	nm_Walk(l, BackKey, LeftKey)
	Sleep 20
	nm_Walk(diaMaskOffset + diaMaskDriftComp, BackKey, LeftKey)
	Sleep 20
	nm_Walk(diaMaskOffset, FwdKey, RightKey)
	Sleep 20
	if (A_Index != 2 && digistops) {
		Send "{" ZoomOut " 5}"
		Sleep 700
	}
	nm_Walk(s, BackKey, RightKey)
	Sleep 20
	nm_Walk(l, FwdKey, RightKey)
	Sleep 20
	nm_Walk(s, BackKey, RightKey)
	Sleep 20
	nm_Walk(h, BackKey, LeftKey)
	Sleep 20
	Send "{" RotRight " 1}"
	Sleep 35
	nm_Walk(h, BackKey)
	Sleep 20
	nm_Walk(s, RightKey)
	Sleep 20
	nm_Walk(l, FwdKey)
	Sleep 20
	nm_Walk(s, RightKey)
	Sleep 20
	nm_Walk(honeyBeeOffset + honeyBeeDriftComp, RightKey)
	Sleep 20
	nm_Walk(honeyBeeOffset, LeftKey)
	Sleep 20
	if (A_Index = 2 && digistops) {
		Send "{" ZoomOut " 5}"
		Sleep 600
	}
	nm_Walk(l, BackKey)
	Sleep 20
	Send "{" RotLeft " 2}"
	Sleep 35
	nm_Walk(l, FwdKey)
	Sleep 20
	nm_Walk(s, RightKey)
	Sleep 20
	nm_Walk(l, BackKey)
	Sleep 20
	nm_Walk(s, RightKey)
	Sleep 20
	nm_Walk(h, FwdKey)
	Sleep 20
	Send "{" RotRight " 2}"
	Sleep 35
	nm_Walk(h, FwdKey, LeftKey)
	Sleep 20
	if (A_Index != 2 && digistops) {
		Send "{" ZoomOut " 5}"
		Sleep 850
	}
	nm_Walk(s, FwdKey, RightKey)
	Sleep 20
	nm_Walk(l, BackKey, RightKey)
	Sleep 20
	nm_Walk(s, FwdKey, RightKey)
	Sleep 20
	nm_Walk(l, FwdKey, LeftKey)
	Sleep 20
	Send "{" RotLeft " 1}"
	Sleep 35
	nm_Walk(l, LeftKey)
	Sleep 20
	nm_Walk(s + cornerFDC, BackKey)
	Sleep 20
	nm_Walk(l, RightKey)
	Sleep 20
	nm_Walk(s + cornerFDC, BackKey)
	Sleep 20
	nm_Walk(h, LeftKey)
	Sleep 20
	Send "{" RotRight " 1}"
	Sleep 35
	nm_Walk(h, BackKey, LeftKey)
	Sleep 20
	nm_Walk(s, BackKey, RightKey)
	Sleep 20
	nm_Walk(l, FwdKey, RightKey)
	Sleep 20
	nm_Walk(s, BackKey, RightKey)
	Sleep 20
	nm_Walk(l, BackKey, LeftKey)
	Sleep 20
	Send "{" RotLeft " 2}"
	Sleep 35
	nm_Walk(l, FwdKey, RightKey)
	Sleep 20
	nm_Walk(s, BackKey, RightKey)
	Sleep 20
	nm_Walk(l, BackKey, LeftKey)
	Sleep 20
	nm_Walk(s, BackKey, RightKey)
	Sleep 20
	if (A_Index = 2 && digistops) {
		Send "{" ZoomOut " 5}"
		Sleep 700
	}
	nm_Walk(h, FwdKey, RightKey)
	Sleep 20
	Send "{" RotRight " 2}"
	Sleep 35
}
Send "{" RotDown " 4}"
Sleep 45
