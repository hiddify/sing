package socks

import "time"

// hHandshakeTimeout bounds the exchange with a server that accepted the connection, a variable for
// the tests. Dials have no deadline of their own, so a silent server held the caller for ever.
var hHandshakeTimeout = 15 * time.Second
