package app

// No test may raise an administrator prompt: the service of the machine the
// tests run on is left as it is.
func init() { serviceAutoRefresh = false }
