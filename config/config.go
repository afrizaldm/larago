package config

type Config interface {
	Load()
}

// Reset clears the config singleton, for tests that change the environment.
func Reset() {
	AppConfigInstance = nil
	DatabaseConfigInstance = nil
}
