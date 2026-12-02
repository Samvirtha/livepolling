package handlers

import "time"

// timeNowUTC is an injectable clock seam: tests can freeze time by
// swapping this variable instead of stubbing the whole stdlib.
var timeNowUTC = time.Now().UTC
